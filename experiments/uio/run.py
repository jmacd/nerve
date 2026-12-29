import fcntl
import os
import signal
import subprocess
import sys
import time
from contextlib import ExitStack, contextmanager
from ctypes import c_uint32

from uio.ti.icss import Icss
from uio.ti.icss.program import Program


def interrupted(signum, frame):
    raise SystemExit(128 + signum)


def wait_idle(cores, timeout):
    deadline = time.monotonic() + timeout
    while not all(core.halted for core in cores):
        if time.monotonic() >= deadline:
            raise RuntimeError("PRUs still running")
        time.sleep(0.001)


def stop_on_blank(core):
    # scan.c checks this word between rows, never during an exposure.
    core.map(c_uint32, 0x1ffc).value = 1
    wait_idle([core], 0.25)


def load(core, path):
    # Avoid subsystem initialization: it also resets the other core.
    program = Program.load(path)
    for memory in program.memories:
        for segment in memory.segments:
            if memory.name not in ("iram", "dram") or segment.end > 0x2000:
                raise RuntimeError(f"{path} exceeds private RAM")
        memory.write_into(getattr(core, memory.name))
    return program.entrypoint


@contextmanager
def running(core, entry, shared=False):
    old_pc = core.reset_pc
    old_c28 = core.c[28]
    try:
        if shared:
            core.c[28] = 0x10000
        core.run(pc=entry, profiling=True)
        yield
    finally:
        core.halt()
        core.reset(pc=old_pc, profiling=False)
        if shared:
            core.c[28] = old_c28
        if not core.halted:
            raise RuntimeError("PRU failed to stop")


def play(command, fd, timeout):
    env = dict(os.environ, NERVE_UIO_FD=str(fd))
    # Give the lab a chance to blank the display and reset controller LEDs
    # before releasing the PRUs on an interrupt or SSH disconnect.
    with subprocess.Popen(command, env=env, pass_fds=(fd,), start_new_session=True) as child:
        try:
            status = child.wait(timeout=timeout)
        finally:
            if child.poll() is None:
                child.terminate()
                try:
                    child.wait(timeout=2)
                except subprocess.TimeoutExpired:
                    child.kill()
        if status:
            raise SystemExit(f"{command[0]} exited with status {status}")


probes = ("verify", "pipeline", "scan", "stress")
demos = ("dark", "layout", "purple", "gradient", "spirals")
players = ("lab", "play")
target = sys.argv[1] if len(sys.argv) == 2 else "verify"
visible = target.startswith("visible-")
mode = target.removeprefix("visible-")
if len(sys.argv) > 2 or mode not in probes + demos + players:
    raise SystemExit("usage: run.py [pipeline|scan|stress|dark|[visible-]{layout,purple,gradient,spirals,lab,play}]")
if visible and (mode in probes or mode == "dark"):
    raise SystemExit(f"{mode} cannot enable panel output")
artwork = mode in demos + players
pipeline = mode != "verify"
gpio = artwork or mode in ("scan", "stress")
if artwork:
    for name, default in (("NERVE_REFRESH", "200"), ("NERVE_SEED", "original"), ("NERVE_BRIGHT", "0")):
        if os.environ.get(name, default) != default:
            raise SystemExit(f"UIO requires {name}={default}")
    fps = int(os.environ.get("NERVE_FPS", "20"))
    profile = os.environ.get("NERVE_PROFILE", "0")
    overlap = os.environ.get("NERVE_PIPELINE", "1")
    if not 0 <= fps <= 200 or profile not in ("0", "1") or overlap not in ("0", "1"):
        raise SystemExit("use 0-200 fps and 0 or 1 for NERVE_PROFILE and NERVE_PIPELINE")
    args = [f"-mode={mode}", f"-fps={fps}"]
    if mode in players:
        if not fps or profile != "0" or overlap != "1":
            raise SystemExit("lab and play require pipelining, positive fps and no profiling")
        if mode == "lab" and not os.environ.get("NERVE_MIDI"):
            raise SystemExit("set NERVE_MIDI to the Launch Control XL device")
        command = ["./lab", *args, "-duration=" + os.environ.get("NERVE_DURATION", "0")]
    else:
        command = ["./gradient", *args, f"-profile={profile}", f"-pipeline={overlap}"]
signal.signal(signal.SIGINT, interrupted)
signal.signal(signal.SIGHUP, interrupted)
signal.signal(signal.SIGTERM, interrupted)
pruss = Icss("/dev/uio/pruss/module")
fd = pruss.fileno()
try:
    fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
except BlockingIOError:
    raise SystemExit("PRUSS is already in use")
if pruss.region(0).address != 0x4a300000 or pruss.region(1).name != "ddr":
    raise RuntimeError("expected AM335x PRUSS and DDR on UIO maps 0 and 1")
if pruss.ddr.size < 2 * 64 * 64 * 6:
    raise RuntimeError("DDR region too small for two RGB16 frames")
# An orphaned scanner stops both PRUs after two seconds without uploads.
# Never force a running core to stop just because we acquired the UIO lock.
wait_idle(pruss.cores, 2.25)
if pruss.cfg.standbyreq or pruss.cfg.mwait or pruss.cfg.ocp & (3 if gpio else 2):
    raise RuntimeError("PRUs require direct OCP addressing for DDR and GPIO")

with ExitStack() as stack:
    if gpio:
        from panel_pins import panel_pins
        stack.enter_context(panel_pins())
    if pipeline:
        scanner = "uio-stress.out" if mode == "stress" else "uio-scan.out"
        if visible:
            scanner = "uio-visible.out"
        consumer = load(pruss.core0, scanner if gpio else "consume.out")
    producer = load(pruss.core1, "produce.out" if pipeline else "verify.out")
    pruss.ddr.fill(length=2 * 64 * 64 * 6)
    pruss.core1.map(c_uint32 * 12, 0x1f00)[:] = [pruss.ddr.address] + [0] * 11
    if pipeline:
        stack.enter_context(running(pruss.core0, consumer))
    stack.enter_context(running(pruss.core1, producer, shared=pipeline))
    if visible:
        stack.callback(stop_on_blank, pruss.core0)
    if artwork:
        play(command, fd, None if mode in players else 38)
    else:
        subprocess.run(["./frames", str(fd), *sys.argv[1:]], pass_fds=(fd,), check=True, timeout=15)
