import fcntl
import signal
import subprocess
import sys
from contextlib import ExitStack, contextmanager
from ctypes import c_uint32

from uio.ti.icss import Icss
from uio.ti.icss.program import Program


def interrupted(signum, frame):
    raise SystemExit(128 + signum)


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


if sys.argv[1:] not in ([], ["pipeline"]):
    raise SystemExit("usage: run.py [pipeline]")
pipeline = len(sys.argv) == 2
signal.signal(signal.SIGHUP, interrupted)
signal.signal(signal.SIGTERM, interrupted)
pruss = Icss("/dev/uio/pruss/module")
fd = pruss.fileno()
fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
if pruss.region(0).address != 0x4a300000 or pruss.region(1).name != "ddr":
    raise RuntimeError("expected AM335x PRUSS and DDR on UIO maps 0 and 1")
if pruss.ddr.size < 2 * 64 * 64 * 6:
    raise RuntimeError("DDR region too small for two RGB16 frames")
if not all(core.halted for core in pruss.cores):
    raise RuntimeError("both PRUs must be idle")
if pruss.cfg.standbyreq or pruss.cfg.mwait or pruss.cfg.ocp & 2:
    raise RuntimeError("PRU1 requires direct access to DDR through the OCP port")

if pipeline:
    consumer = load(pruss.core0, "consume.out")
producer = load(pruss.core1, "produce.out" if pipeline else "verify.out")
pruss.core1.map(c_uint32 * 12, 0x1f00)[:] = [pruss.ddr.address] + [0] * 11

with ExitStack() as stack:
    if pipeline:
        stack.enter_context(running(pruss.core0, consumer))
    stack.enter_context(running(pruss.core1, producer, shared=pipeline))
    # At 200 MHz the free-running cycle counters saturate after 21 seconds.
    subprocess.run(["./frames", str(fd), *sys.argv[1:]], pass_fds=(fd,), check=True, timeout=15)
