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
