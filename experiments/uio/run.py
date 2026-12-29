import fcntl
import signal
import subprocess
from ctypes import c_uint32

from uio.ti.icss import Icss
from uio.ti.icss.program import Program


def interrupted(signum, frame):
    raise SystemExit(128 + signum)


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

# Subsystem initialization resets both cores. Load only PRU1's private RAM.
core = pruss.core1
program = Program.load("verify.out")
for memory in program.memories:
    for segment in memory.segments:
        if memory.name not in ("iram", "dram") or segment.end > 0x2000:
            raise RuntimeError("firmware exceeds PRU1 private RAM")
    memory.write_into(getattr(core, memory.name))
core.map(c_uint32 * 5, 0x1f00)[:] = (pruss.ddr.address, 0, 0, 0, 0)

old_pc = core.reset_pc
try:
    core.run(pc=program.entrypoint, profiling=True)
    subprocess.run(["./frames", str(fd)], pass_fds=(fd,), check=True, timeout=15)
finally:
    core.halt()
    core.reset(pc=old_pc, profiling=False)
    if not core.halted:
        raise RuntimeError("PRU1 failed to stop")
