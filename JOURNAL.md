# Optimization journal

We're trying to make the 64x64 display respond more quickly to live
input while keeping smooth color, steady light and a 200 Hz refresh.
The [profiling instructions](README.md#measuring-the-display-pipeline)
apply to every pattern.

## 2026-12-28 — Where does a frame go?

On `nervekit` the gradient kept up with the 20 fps ticker. The first
spirals run with the Launch Control XL (`nerve-lab-0009`) managed
16.7 fps. Both runs refreshed at 199.9 Hz with zero late rows.

We added an optional profiling build of PRU1 and timed the Go stages.
The ordinary PRU1 instruction section was byte-for-byte identical to
the previous build. With profiling on and the ticker off, we measured
the following in `nerve-lab-0010`:

| ARM wall time (ms) | Dark mean | Spirals mean | Spirals p95 |
| --- | ---: | ---: | ---: |
| Input and drawing | 0.002 | 47.909 | 48.819 |
| Packing | 0.944 | 0.563 | 0.657 |
| 64 RPMsg writes | 2.160 | 1.880 | 2.174 |
| Waiting for acknowledgement | 6.923 | 9.588 | 10.209 |
| Whole frame | 10.133 | 60.048 | 60.300 |

Dark sent 198 black frames at 98.7 fps. Spirals sent 500 frames at
16.7 fps. Its shortest and longest frames took 55.186 and 65.044 ms:
close to 11 and 13 refreshes, with the mean near 12.

| PRU1 mean time per row (us) | Dark | Spirals |
| --- | ---: | ---: |
| DDR copy | 12.49 | 12.48 |
| Dithering | 67.84 | 67.84 |
| Bitplanes and overhead | 166.25 | 166.25 |
| Total preparation | 246.58 | 246.57 |

PRU1 ran concurrently with the ARM and PRU0. Preparing a row took about
79% of the 312.5 us available. The largest share went to packing the
GPIO words and loop overhead. Receiving and storing a whole upload on
PRU1 took 0.493 ms for spirals.

## 2026-12-28 — Draw while the display finishes the previous frame

The 9.588 ms wait was longer than packing and sending all 64 packets.
After the last write, Go can already reuse the artwork buffer. We moved
the acknowledgement read to just before the next upload. This keeps one
frame in flight, with no extra render queue. We still check every reply,
including the last one before blanking.

With the same drawing and upload costs, hiding the entire wait would
give us about 50.5 ms per frame, or 19.8 fps. Dark has almost no work
to overlap. It ran at 98.4 fps in `nerve-lab-0011`, with 199.9 Hz refresh
and zero late rows.

We ran spirals twice on `nervekit` with the same Go binary, PRU firmware
and Launch Control XL. Each command lights the panels for 30 seconds.

```sh
cd ~/nerve-lab-0011
export NERVE_PROFILE=1 NERVE_FPS=0 NERVE_MIDI=/dev/snd/midiC1D0
NERVE_PIPELINE=0 sh run.sh spirals
NERVE_PIPELINE=1 sh run.sh spirals
```

| Spirals | Wait immediately | Draw before waiting |
| --- | ---: | ---: |
| Frames | 500 | 622 |
| Artwork fps | 16.6 | 20.7 |
| Mean input and drawing (ms) | 48.586 | 45.874 |
| Mean packing (ms) | 0.546 | 0.542 |
| Mean RPMsg writes (ms) | 1.894 | 1.745 |
| Mean acknowledgement wait (ms) | 8.968 | 0.091 |
| Mean frame (ms) | 60.118 | 48.310 |
| 95th percentile frame (ms) | 60.381 | 50.295 |
| Refresh Hz | 199.9 | 199.9 |
| Late rows | 0 | 0 |
| Maximum PRU0 row (us) | 197.8 | 197.7 |
| Mean PRU1 preparation (us/row) | 246.57 | 246.57 |
| Maximum PRU1 preparation (us) | 252.0 | 250.8 |

We delivered 24% more artwork frames. Of the 11.808 ms saved per frame,
8.877 ms came from spending less time blocked on the reply. The display
still takes a full scan to show the frame. Most replies were waiting
for Go by the time it asked for them.

Input and drawing also took 2.712 ms less on average, which explains
most of the gain beyond our estimate. We haven't isolated why. The MIDI
receive counter advanced by 48 bytes across the pair of runs. For a
repeatable comparison without live input, unset `NERVE_MIDI`.

We kept pipelining on by default. At 20 fps we have 50 ms to deliver
each frame. The pipelined mean fits, though the 95th percentile still
slightly exceeds that budget.

## 2026-12-28 — Pack five bitplanes at once

PRU1 spent about two thirds of its preparation time packing bitplanes
and doing loop bookkeeping. `dispru prepare-profile.out` showed that the
inner loop loaded the same 12 channel values from the stack five times
per column, once for each plane.

The widest group of GPIO pins spans six bits. Five groups of six fit
in one 32-bit word. We built a 128-byte table that spreads the bits of
each intensity six positions apart. For example, 5 (binary 101) sets
bits 0 and 12. Shifting this word to a pin's position places that
channel in all five planes at once.

We combine the channels into three words, one each for GPIO0 pins 22-27
and GPIO2 pins 1-5 and 22-24. The inner loop extracts one plane and
shifts the three words by six. It went from 63 to 14 instructions per
plane, with no channel reloads.

Before running the firmware, we compiled the old and new packing code
on the BeagleBone's ARM. For each of the five planes we tried every
12-channel on/off combination, varying the other bits across 64 columns.
All 13,107,200 GPIO words matched.

We kept the Go binary, PRU0 and launcher identical and ran
`NERVE_PROFILE=1 NERVE_FPS=0 sh run.sh dark` in each directory.

| Time per row (us) | Original (`nerve-lab-0011`, `9e0be8d`) | Packed (`nerve-lab-0012`) |
| --- | ---: | ---: |
| Mean DDR copy | 12.49 | 12.44 |
| Mean dithering | 67.84 | 67.84 |
| Mean bitplanes and overhead | 166.25 | 66.41 |
| Mean PRU1 preparation | 246.58 | 146.69 |
| Maximum PRU1 preparation | 248.4 | 149.7 |
| Maximum PRU0 row | 197.4 | 197.7 |
| Mean time left in the 312.5 us budget for PRU1 | 65.92 | 165.81 |

Packing and overhead fell by 60%, and total preparation fell by 41%.
Both runs refreshed at 199.9 Hz with zero late rows. Black frame
delivery stayed about the same (99.7 vs. 99.4 fps). We gained nearly
100 us per row for PRU1. PRU0 now takes longer than PRU1 at their
observed maxima, so the scanner is the next place to look for a higher
refresh rate.

## 2026-12-28 — Write changes to the data pins

PRU0 clocks 64 columns on each of five planes. The original loop issued
four data writes and two clock writes per column, even when two adjacent
columns were identical.

We tried a hardware loop in PRU assembly. It loaded the two GPIO words
together, kept the masks in registers and prepared the next column while
the clock was low. It still issued all six writes. The mean on black
frames went from 196.8 to 197.2 us per row. We dropped the assembly.

Instead, [the C loop](firmware/scan.c) establishes every data pin on
the first column of each plane. After that it sends a CLEAR only for
falling bits and a SET only for rising bits. We keep all 64 clock pulses
and the original programmed delays. The time saved is spent blanked.

We compared the two C loops with output enable held high. A temporary
scanner timed the row before the wait for the 312.5 us deadline. For the
fixed patterns we averaged 256 rows. For the spirals we used a running
average over the 30-second animation with the ticker off and no MIDI.

| Mean PRU0 time per row (us) | Original (`3422462`) | Changes only |
| --- | ---: | ---: |
| All black | 196.8 | 142.3 |
| Complementary pin patterns, four columns each | 196.8 | 148.5 |
| Complementary pin patterns, one column each | 196.8 | 197.2 |
| Spirals | 196.7 | 149.4 |

The spirals took 24% less PRU0 time, saving 47.3 us per row. Both runs
delivered 21.3 artwork fps at 199.9 Hz with zero late rows. Alternating
the pins every column still needs all four data writes, so we kept the
200 Hz target. Black frames alone now overstate the available margin.

On the BeagleBone's ARM we ran the selected `shift` function against
simulated registers for all 4,096 by 4,096 transitions of the 12 data
lines. The values at the clock edges, pin masks, clock count and latch
sequence matched. The normal scanner is installed in `nerve-lab-0014`;
`nerve-lab-0012` has the original loop with the same Go and PRU1 binaries.

We then watched both patterns on the panels with the normal scanner.
The white diagonal crossed the seam and the green bars counted up from
one to four. The spirals looked clean with MIDI enabled. Both runs held
20.0 artwork fps and 199.9 Hz refresh with zero late rows. The longest
row took 143.6 us for layout and 152.9 us for spirals.

## 2026-12-28 — Is 300 Hz better?

**We preferred 200 Hz.** The spirals showed visible banding at 300 Hz
with matched light. The brighter 300 Hz version had similar or slightly
less banding. We kept 200 Hz as the default.

In `nerve-lab-0015` we shortened the row period from 62,500 to 41,667
PRU cycles (312.5 to 208.3 us). The scanner's exposure delays stayed
the same. At 20 artwork fps that gives us 15 scans instead of 10 per
artwork frame. Using the original light per scan commands 50% more light
per second.

For a comparison at the same average light, PRU1 distributes two scans'
worth of each steady color over three. For a 12-bit target `v`, it feeds
`floor((2*v + phase)/3)` into the fractional accumulator, cycling through
phases 0, 1 and 2. The three contributions sum to `2*v`, including near
black. We checked the light and final remainder for all 4,096 levels,
three starting phases and 256 initial remainders on the ARM.

### Row budget

The first matched implementation spent 204.48 us preparing a row on
average and missed 5,906 row deadlines in the uncapped profiling run.
Two lookup tables and an unsigned shift brought that down to 188.63 us
and zero late rows. The tables use 1,280 bytes of PRU1 local memory.

`stress` runs the alternating-column case from the previous experiment
with output disabled. We ran `NERVE_PROFILE=1 NERVE_FPS=0 sh run.sh stress`
with the three refresh settings below.

| Blanked stress | 200 Hz | 300 Hz matched | 300 Hz brighter |
| --- | ---: | ---: | ---: |
| Measured refresh (Hz) | 199.9 | 299.7 | 299.7 |
| Maximum PRU0 row (us) | 197.9 | 198.0 | 198.4 |
| Maximum PRU1 preparation (us) | 148.9 | 191.4 | 148.2 |
| Late rows | 0 | 0 | 0 |

The slowest observed row left about 10 us at 300 Hz. Black pixels alone
would have suggested much more room: the ordinary 300 Hz scanner took
at most 142.3 us with black pixels.

### Visual comparison

We ran each version for 30 seconds with three seconds of darkness
between them. MIDI and profiling were off, with pipelining on and the
artwork target at 20 fps.

```sh
cd ~/nerve-lab-0015
sh run.sh spirals
NERVE_REFRESH=300 sh run.sh spirals
NERVE_REFRESH=300 NERVE_BRIGHT=1 sh run.sh spirals
```

| Spirals | 200 Hz | 300 Hz matched | 300 Hz brighter |
| --- | ---: | ---: | ---: |
| Artwork fps | 20.0 | 19.8 | 20.0 |
| Measured refresh (Hz) | 199.9 | 299.7 | 299.7 |
| Maximum PRU0 row (us) | 152.6 | 150.8 | 152.4 |
| Maximum PRU1 preparation (us) | 148.1 | 189.6 | 151.0 |
| Late rows | 0 | 0 | 0 |

The brighter version used the original dithering and still showed
banding. The cause remains open. Meeting every row deadline tells us
the scanner kept up; the panels settled which version we liked.

## 2026-12-28 — Do the bands follow the starting phases?

On a second look, both 300 Hz versions had better purples. The bands
were vertical and fixed on the display. On each panel, columns 0-7
and 24-31 looked dimmer than columns 8-23.

That 8-16-8 grouping also appears in PRU1's starting remainders. At a
given shift clock, the second lane adds 128 to the row offset modulo
256. Columns 8-15 and 16-23 get the same sequence, as do 0-7 and 24-31.

In `nerve-lab-0016` we ran the [phase comparison](README.md#comparing-dither-phases)
twice: original, shuffled, then all zero. We kept matched 300 Hz light,
the 20 fps artwork target and the same spirals, with MIDI off. Each run
lasted 30 seconds with three seconds of darkness between runs.

The shuffle changed 4,075 of 4,096 starting values. Each 16x16 patch
still contained every phase exactly once. The third run removed the
spatial seed pattern entirely. All six runs refreshed at 299.7 Hz with
zero late rows.

We couldn't see a difference between the three versions. That weakens
the case for the starting pattern as the cause of the bands. All three
still accumulated fractional light and used the same scan timing.

## 2026-12-28 — Is one side of a pair brighter?

On each panel, columns 0-15 and 16-31 share the same 16 row addresses.
The brighter middle would mean the second lane was brighter at addresses
0-7 and the first lane was brighter at addresses 8-15.

In `nerve-lab-0017` we ran `NERVE_REFRESH=300 sh run.sh purple`. We lit
both lanes, then each alone. The stationary field requested 2 us of red
and 4 us of blue on every scan, so the accumulator never had a fraction
to carry. The display refreshed at 299.7 Hz with zero late rows.

The purple looked flat, with no visible bands. At this exposure we saw
no fixed brightness difference within a lane or from lighting its partner.
The field also removed motion, color gradients and changes in pixel data
along the shift register. We still need to separate those effects from
fractional dithering.

## 2026-12-28 — Shared DDR on Debian 13

On `marine1`, a BeagleBone Black without a cape, the stock `7.3.9-bone15`
kernel exposes 256 KiB of DDR through `uio_pruss`. We used 48 KiB for
two 64x64 RGB16 frames. [Go](experiments/uio/host/main.go) packs a
changing pattern in J1/J2 scan order, copies it to alternating banks and
publishes a sequence number in PRU1 local RAM. [PRU1](experiments/uio/verify.c)
copies one row at a time, checks every channel against the sequence and
pixel coordinates, then acknowledges the frame. Go polls for that reply
before writing another frame. PRU0 stays stopped.

We tried two ways of copying the same 24 KiB. With Go 1.25.5 on ARMv7,
array assignment emitted a loop of 16-bit stores. The built-in `copy`
used `runtime.memmove` with multiple-register loads and stores.

| ARM wall time (ms) | 20 fps mean | p95 | p99 | Max | Uncapped mean |
| --- | ---: | ---: | ---: | ---: | ---: |
| Array assignment + publish | 1.962 | 2.170 | 3.335 | 3.626 | 1.835 |
| `copy` + publish | 0.584 | 0.830 | 1.516 | 2.136 | 0.474 |
| `copy` through verification reply | 1.214 | 1.459 | 2.046 | 2.734 | 1.107 |

Each run verified 100 paced frames and 1,000 uncapped, then caught an
intentional one-bit error in blue at (63,63). We kept `copy`. Packing
took another 0.191 ms on average at 20 fps. PRU1's DDR reads averaged
11.8 us per row, included in the reply time.

### What we'll keep for the 64x64 display

We'll use **UIO on the stock 7.3-bone kernel** for the two-panel port.
On `marine1` we can publish a frame in well under 1 ms on average
using the DDR that Linux already provides. We'll keep `nervekit`
running the 5.10 RPMsg player as our reference.

On `nervekit` the 64 RPMsg writes averaged 1.745 ms with uncapped
spirals. The boards and workloads differ, and the replies mean different
things. Here PRU1 replies when it has checked the pixels. On `nervekit`
it waits until PRU0 has displayed the last row.

UIO changes how Go fills the framebuffer. EDMA would change how PRU1
fetches a row. At 11.8 us out of 312.5 us per row, we'll keep `memcpy`
for now.

## 2026-12-28 — Two PRUs without panels

We ran both PRUs on `marine1` with the same [dither and bitplane
loops](firmware/rows.h) as the display. [PRU1](experiments/uio/produce.c)
switches DDR banks at the start of a scan and prepares rows in the
two slots in PRU0's local RAM. [PRU0](experiments/uio/consume.c) checks
the words for both GPIO banks on every clock of all five planes. It
allows 312.5 us per row and acknowledges the frame through PRU1 after
the last row. All the pins stay as they were.

Go steps through 16 shades of gray, each halfway between two exposure
steps. That gives PRU0 a prediction independent of the framebuffer:
lanes 0 and 2 trade the extra step with lanes 1 and 3 on every scan.
We can catch a frozen dither pattern even when the artwork stays the
same for ten scans.

| `nerve-uio-0002` | 20 fps | Uncapped |
| --- | ---: | ---: |
| Artwork frames | 100 | 200 |
| Measured artwork fps | 20.0 | 100.0 |
| Refresh Hz | 200.0 | 200.0 |
| Mean pack (ms) | 0.186 | 0.117 |
| Mean DDR copy + publish (ms) | 0.568 | 0.478 |
| Mean DDR copy through last-row reply (ms) | 7.107 | 9.757 |
| 95th percentile through reply (ms) | 8.167 | 9.906 |

We saw **zero late rows in 1,391 scans**. PRU1 took 135.3 us per row
on average and at most 141.5 us. PRU0's longest check took 48.8 us.
Driving the GPIOs will take longer. After the timed runs we flipped
one bit of blue at (63,63). PRU0 stopped at row address 15, clock 63,
and the bad frame went unacknowledged.

Uncapped, we counted 398 scans between the first and last of 200
replies. By the time Go sees a reply, PRU1 has already prepared row
zero of the next scan. With one upload in flight, a new frame takes
effect every other scan. The host polls for each reply during this
experiment; the times include that wait.

### Repeat the GPIO-free experiments

The December 15 Debian 13.8 image has the UIO overlay, TI compiler and
`/opt/source/py-uio` examples installed. Use an idle board with both
PRUs stopped and no other users of the UIO memory. From the Mac, run
the installed single-PRU pixel check or the two-PRU bitplane check:

```sh
ssh noyo@marine1 'cd ~/nerve-uio-0001/experiments/uio && make run'
ssh noyo@marine1 'cd ~/nerve-uio-0002/experiments/uio && make pipeline'
```

To build from source, run these commands from the repository root.
Choose a fresh directory on the board.

```sh
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -o experiments/uio/frames ./experiments/uio/host
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -o experiments/uio/ ./cmd/gradient ./cmd/lab
ssh noyo@marine1 'mkdir ~/nerve-uio && cd ~/nerve-uio && mkdir -p firmware experiments/uio'
scp firmware/{pipeline.h,rows.h,slots.cmd,scan.c} noyo@marine1:nerve-uio/firmware/
scp experiments/uio/{frames,gradient,lab,Makefile,*.py,*.h,*.c} noyo@marine1:nerve-uio/experiments/uio/
ssh noyo@marine1 'cd ~/nerve-uio/experiments/uio && make run && make pipeline'
```

## 2026-12-28 — Blanked GPIO scans on Debian 13

On `marine1` the HDMI overlay claimed P8-27, P8-28 and P8-29 even
with the monitor disconnected. We saved `/boot/uEnv.txt` as
`~/nerve-uio-0003/uEnv.txt.before`, uncommented just
`disable_uboot_overlay_video=1` and rebooted. All 19 J1/J2 pads then
had GPIO mode 7 with input receivers enabled. We kept the stock UIO
overlay and kernel.

The [launcher](experiments/uio/panel_pins.py) finds each GPIO bank
by its hardware address. On this boot GPIO0, GPIO1 and GPIO2 appeared
as `gpiochip3`, `gpiochip0` and `gpiochip1`. We use libgpiod to claim
OE first and hold it high. Both PRUs stop before the lines return to
inputs, with OE last on its pull-up.

**Use a bare board with P8 and P9 disconnected.** Both commands drive
the headers. `scan` shifts PRU1's dithered data. `stress` switches all
twelve data lines every clock. Both run the [panel scanner](firmware/scan.c)
with output disabled and all five exposure delays intact.

```sh
ssh noyo@marine1 'cd ~/nerve-uio-0003/experiments/uio && make scan'
ssh noyo@marine1 'cd ~/nerve-uio-0003/experiments/uio && make stress'
```

| `nerve-uio-0003` | Scan | Stress |
| --- | ---: | ---: |
| Refresh Hz | 199.9 | 199.9 |
| Complete scans | 1,391 | 1,391 |
| Late rows | 0 | 0 |
| Maximum PRU0 row (us) | 160.6 | 201.2 |
| Maximum PRU1 preparation (us) | 141.2 | 142.0 |
| Mean DDR copy + publish at 20 fps (ms) | 0.537 | 0.544 |
| Mean DDR copy through last-row reply at 20 fps (ms) | 7.732 | 7.859 |

The slowest row left 111.3 us of the 312.5 us budget. These times
include reading back all 19 pads after the last plane of each row.
The settled levels matched the last pixel, row address, low clock
and latch, and high OE. We still need the cape and panels to judge
the clock edges under load and the light they produce.

## 2026-12-28 — Artwork over UIO

We ran the existing Go player and lab on `marine1` in `nerve-uio-0004`.
The [launcher](experiments/uio/run.py) passes an open UIO descriptor
to `display.Open` through `NERVE_UIO_FD`. Without that descriptor the
player uses the original RPMsg device. The probes and player share the
[DDR upload and acknowledgement code](internal/uio/uio.go).

The PRU cycle counters stop after about 21 seconds at 200 MHz. The
short probes finished before then. For playback we restart each
counter at the start of each row, as on `nervekit`.

We ran `NERVE_PROFILE=1 make spirals` for 30 seconds with the headers
disconnected. The player delivered 20.0 artwork fps at 199.9 Hz refresh
with zero late rows. PRU0 took at most 148.3 us per row. PRU1 averaged
135.38 us and took at most 137.4 us.

| ARM wall time (ms) | Mean | 95th percentile |
| --- | ---: | ---: |
| Input and drawing | 44.581 | 46.003 |
| Packing | 0.197 | 0.256 |
| DDR copy and publish | 0.580 | 0.855 |
| Remaining wait for reply | 0.019 | 0.015 |
| Work before pacing | 45.417 | 47.186 |

We sent MIDI bytes through a pseudo-terminal in place of the Launch
Control XL. The lab switched to spirals, sent LED updates and saved
brightness at 0.5. `make play` loaded that calibration for clouds.
With the same correction we checked all 4,096 pixels of the layout
pattern in DDR, including the four lanes and the white diagonal.
The last upload was black. We still need to try the physical controller
and look at the panels.

### Before changing `nervekit`

Use a **spare microSD card** with the non-flashing BeagleBone Black
Debian 13.8 IoT image (December 15, 2026, 7.3-bone). Keep the original
card and eMMC intact. The original installation used the card for
`/home`. Confirm the mounts with `findmnt -T /` and `findmnt -T "$HOME"`
and save the current calibration off the board before swapping cards.
Check `NERVE_CALIBRATION` and `~/.config/nerve/calibration.json`.

Power down and disconnect power to both the board and panels before
changing the hardware. Start with the cape removed. Confirm the new
card is the root filesystem, `uname -r` reports the intended kernel,
and the new account can administer the board. Repeat the GPIO-free
checks first, then the [blanked GPIO scans](#2026-12-28--blanked-gpio-scans-on-debian-13)
and [artwork runs](README.md#blanked-playback-on-debian-13). Keep the
original installation for the visual comparison.

## 2026-12-28 — Enabling output between blank frames

We built a separate `uio-visible.out` in `nerve-uio-0005`. PRU0 holds
OE high through the player's first black frame. It selects the enable
mask at row address zero, outside the exposure delays. On exit the
launcher asks PRU0 to stop between rows by writing the last word of
its local RAM at `0x1ffc`. The visible scanner uses 1,276 of 8,192
instruction bytes, 60 more than the blanked scanner.

With `marine1`'s headers disconnected we sampled P8-26 through the
launcher's GPIO request. All 13,809 samples during `make dark` were
high. During `make visible-layout` all 176 startup samples were high,
then we saw 1,214 low and 10,959 high samples during artwork. That
confirms switching. Measuring the individual pulse widths would take
a scope or logic analyzer.

`NERVE_PROFILE=1 make visible-spirals` delivered 600 artwork frames
at 20.0 fps, 199.9 Hz refresh and zero late rows. The longest PRU0
row took 148.1 us and the longest PRU1 preparation took 140.2 us.
The final DDR bank was black. Interrupting the layout also left both
PRUs stopped and the pins as inputs.

We restarted from an unclaimed output and after a launcher exited
without cleanup. The next launch waits up to 2.25 seconds for the
existing two-second artwork watchdog, claims OE high first and
clears both DDR banks. It refuses a held UIO lock, a busy line or
a core that stays active. Both pads on P9-41 and both on P9-42 must
already be inputs. The next check is the [layout on the panels](README.md#visible-playback-on-debian-13).
