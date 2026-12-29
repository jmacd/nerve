# Nerve

Nerve is an experiment in slow animation, ambient artwork, and signage on
HUB75 LED panels, inspired by [Fadecandy](https://scanlime.org/2013/11/fadecandy-easier-tastier-and-more-creative-led-art/).

The goal is a thirty-second fade from black so smooth you can't tell when
the LEDs first turn on.

## What matters

Color fidelity, smooth gradients, and steady light at low intensities come
first. We can trade peak brightness and animation speed for those qualities.
Even when the artwork changes slowly, the panels need to refresh quickly.

The challenge is to see how far we can push a BeagleBone Black and an
Octoscroller cape. The display runs on the original Debian image. On a
second BeagleBone we're [running the player on Debian 13](#blanked-playback-on-debian-13)
using UIO on the stock 7.3-bone kernel, with the headers disconnected.

## Two-PRU animation

The [Launch Control XL lab manual](LAB.md) covers playing the display,
tuning color and brightness, and saving a device calibration that works
with any artwork. Both the lab and the standalone player run on the
BeagleBone.

The [gradient](cmd/gradient/main.go) and [spirals](cmd/gradient/spirals.go)
draw into a 64x64 [`display.Frame`](display/display.go) of linear RGB16
pixels, indexed `frame[y][x]`. Go targets 20 frames per second; the PRUs
refresh and dither the display independently.

### Deploy on Debian 13

**Start with a bare BeagleBone Black and both PRUs idle.** We use the
[Debian 13.8 IoT image with 7.3-bone](https://www.beagleboard.org/distros/beaglebone-black-debian-13-8-2026-12-15-iot-v7-3-x)
and its stock PRU UIO overlay. See the [card swap notes](JOURNAL.md#before-changing-nervekit)
before changing `nervekit`.

From the repository root on the Mac, substitute your SSH login:

```sh
sh experiments/uio/deploy.sh noyo@marine1
```

The [script](experiments/uio/deploy.sh) cross-compiles the Go programs,
copies them and the firmware sources to a new `~/nerve-uio-NNNN`
directory, and builds the PRU images on the board. It runs the two
[GPIO-free checks](JOURNAL.md#repeat-the-gpio-free-experiments) and
reads the pin configuration. Both checks deliberately send one bad
frame; each PRU should report catching it.

On a fresh image HDMI owns three pins. If the final `make pins` check
fails for that reason, back up `/boot/uEnv.txt`, uncomment
`disable_uboot_overlay_video=1` and reboot. Run `make pins` again in
the directory printed by the script. The installed files are ready
to use once that check passes.

### Blanked playback on Debian 13

**Keep P8 and P9 disconnected for these checks.** The commands below
drive the 19 J1/J2 pins at 200 Hz with output enable held high. On
the board, use the directory printed during deployment:

```sh
cd ~/nerve-uio-0007/experiments/uio   # example on marine1
make scan
make stress
make dark
NERVE_PROFILE=1 make spirals
```

From `experiments/uio` on the board, `make layout`, `make purple`,
`make gradient` and `make spirals` run the timed demos. With a Launch
Control XL, select its [raw MIDI device](LAB.md#start-here):

```sh
NERVE_MIDI=/dev/snd/midiC1D0 make lab
NERVE_PATTERN=clouds NERVE_DURATION=30s make play
```

`play` requires a saved calibration. Use `ssh -t` for interactive
sessions. The launcher passes the open UIO descriptor to the player
and stops both PRUs on exit.

### Visible playback on Debian 13

Only `visible-` targets pulse OE. We sampled OE switching on a bare
BeagleBone. The first panel trial on the new image is still ahead.

After the bare-board checks, shut down and disconnect power from the
board and panels. Fit the Octoscroller and connect the two panels to
J1 and J2. Boot the new card and confirm the UIO driver is present.
From `experiments/uio`:

```sh
make dark             # OE stays high; check that both panels stay dark
make visible-layout   # first light: 15 seconds, then black
```

Look for a continuous white diagonal and groups of 1, 2, 3 and 4
green bars. Stop if the panels light during `dark` or the layout is
wrong. Then try `make visible-gradient`, `make visible-purple` or
`make visible-spirals`. The [lab](LAB.md) uses `make visible-lab`
and `make visible-play`. The probes and stress pattern always run
with the display blanked.

### Run the installed gradient

From your Mac, run the original 5.10 RPMsg player on `nervekit`:

```sh
ssh debian@nervekit 'cd ~/nerve-lab-0008 && sh run.sh gradient'
```

The gradient runs for 30 seconds, prints timing statistics, then blanks
the panels and stops both PRUs. To check panel alignment for 15 seconds:

```sh
ssh debian@nervekit 'cd ~/nerve-lab-0008 && sh run.sh layout'
```

Look for one continuous white diagonal from top left to bottom right,
with groups of 1, 2, 3 and 4 green bars across the top.

After a reboot, the old service starts the checkerboard. Stop it and run
the [pin experiment](#visual-lab) before starting the gradient again:

```sh
ssh -t debian@nervekit 'sudo systemctl stop nerve.service && cd ~/nerve-lab-0007 && sh run.sh pins'
```

### Build and run a new copy

These commands use `~/nerve-display` so the installed lab stays intact.
On the host, build the ARM program and copy it with the firmware sources:

```sh
GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -o firmware/ ./cmd/gradient ./cmd/lab
ssh debian@nervekit 'mkdir -p ~/nerve-display'
scp firmware/gradient firmware/lab firmware/Makefile firmware/*.c firmware/*.h \
    firmware/slots.cmd firmware/run.sh debian@nervekit:nerve-display/
```

On the BeagleBone, use the J1/J2 setup verified in the visual lab below.
Both PRUs must be offline, `nerve.service` stopped and GPIO7 and GPIO20
set to input. The pin experiment leaves the board in this state.

```sh
cd ~/nerve-display
make
sh run.sh dark      # check frame delivery and timing with black pixels
sh run.sh stress    # switch every data pin on every clock, output disabled
sh run.sh layout    # inspect panel order for 15 seconds
sh run.sh purple    # compare both RGB lanes together and separately
sh run.sh gradient  # watch the moving gradient for 30 seconds
sh run.sh spirals   # play two spirals for 30 seconds, with or without MIDI
NERVE_MIDI=/dev/snd/midiC1D0 sh run.sh lab   # tune with the Launch Control XL
NERVE_PATTERN=spirals sh run.sh play         # use saved calibration without MIDI
```

### Measuring the display pipeline

Use `dark` to measure frame delivery with black pixels. Use `stress` to
exercise the busiest scan loop for two seconds. PRU0 keeps the panels
blank while alternating all twelve data lines on every clock.
Use the same settings with any artwork to include rendering.
See the [optimization journal](JOURNAL.md) for measurements on `nervekit`.

```sh
NERVE_PROFILE=1 sh run.sh dark
NERVE_PROFILE=1 NERVE_FPS=0 sh run.sh dark
NERVE_PROFILE=1 NERVE_FPS=0 sh run.sh spirals
```

`NERVE_FPS` sets the artwork target (1 to 200, default 20). Zero removes
the ticker. Panel refresh is independent of this setting. By default Go
draws the next frame before reading the previous acknowledgement.
Set `NERVE_PIPELINE=0` to wait immediately after each upload.

`NERVE_PROFILE=1` selects the profiling build of PRU1 and prints timings after
the panels go dark. The ARM table covers the artwork frames, excluding
the initial and final blank uploads. **Work** includes input and drawing,
packet packing, 64 RPMsg writes and the time still spent waiting for a
reply. **Frame** includes work and any wait for the ticker. The first
pipelined frame has no previous reply to wait for, and the last interval
includes draining the final reply.

PRU1 reports time spent receiving each upload and preparing each row
across all refreshes. It measures the DDR copy and dither loop separately.
The rest of preparation includes bitplane packing, loop overhead and the
extra clock reads. The PRUs run concurrently with Go, so their times
overlap the ARM timings. Use the default build for comparison.

### Comparing refresh rates

**Use 200 Hz for artwork.** It looked best on our panels. We saw banding
on the spirals at 300 Hz, even with zero late rows.

```sh
NERVE_REFRESH=300 sh run.sh stress              # output disabled
sh run.sh spirals                               # 200 Hz baseline
NERVE_REFRESH=300 sh run.sh spirals              # match average light
NERVE_REFRESH=300 NERVE_BRIGHT=1 sh run.sh spirals  # 50% more commanded light
```

Both 300 Hz experiments keep the 1 us minimum pulse. By default at
300 Hz, PRU1 distributes two scans' worth of light over three scans.
`NERVE_BRIGHT=1` keeps the original light per scan, increasing average
LED power. The comparison matches programmed exposure, not measured
optical brightness.

### Comparing dither phases

Run `make seeds` on the BeagleBone to build the extra PRU1 images. The
following runs use matched light at 300 Hz. Leave `NERVE_MIDI` unset.

```sh
NERVE_REFRESH=300 NERVE_SEED=original sh run.sh spirals
NERVE_REFRESH=300 NERVE_SEED=shuffle sh run.sh spirals
NERVE_REFRESH=300 NERVE_SEED=zero sh run.sh spirals
```

`original` is the default. `shuffle` rearranges all 256 starting phases
within each 16x16 patch, keeping RGB together. `zero` starts every
accumulator at zero. All three continue dithering on every refresh.

### Comparing the paired RGB lanes

```sh
NERVE_REFRESH=300 sh run.sh purple
```

Look for an even purple field, first across both panels, then on the
left half of each panel, then on the right half. Each field lasts ten
seconds with two seconds of darkness in between. Each lit pixel uses
exactly 2 us of red and 4 us of blue per scan at matched 300 Hz, or
3 us and 6 us at 200 Hz. The fractional remainders stay constant.

### Playing the spirals

Two ribbons wind in opposite directions. Each has its own speed, twist,
hue and warp. The [renderer](graphics/spiral.go) builds the palettes in
Okhsl, averages four samples per pixel and blends the two fields in linear
light. The piece plays itself, fading in and out over two seconds at
each end of the run.

To play along, connect the Launch Control XL to the BeagleBone, select
user template 1 (MIDI channel 1) and use its raw MIDI device:

```sh
ls /dev/snd/midi*
NERVE_MIDI=/dev/snd/midiC1D0 sh run.sh spirals  # substitute your device
```

| Control | First strip (warm) | Second strip (cool) |
| --- | --- | --- |
| Top knob | Speed (CC 13) | Speed (CC 14) |
| Middle knob | Twist (CC 29) | Twist (CC 30) |
| Bottom knob | Hue (CC 49) | Hue (CC 50) |
| Fader | Warp (CC 77) | Warp (CC 78) |

Fader 3 (CC 79) crossfades from warm to cool. Fader 4 (CC 80) controls
brightness. Center a speed knob to stop that ribbon's rotation, then turn
past center to reverse it. Each control [glides](play/parameter.go) to
your setting and stays under your control for the rest of the run.
Untouched controls keep following the original animation.

### Data flow

- Go sends each 24 KiB frame in 64 numbered RPMsg packets. PRU1 writes
  the inactive DDR buffer and changes buffers only at the next scan boundary.
  After `Upload`, Go can reuse the frame. `Wait` checks that PRU0 displayed
  the last row before the next upload. `Present` does both in one call.
- [PRU1](firmware/prepare.c) uses 12 KiB of shared RAM for one fractional
  remainder per color channel. It maps RGB16 into the lab's low-light
  range (12 effective input bits), dithers each refresh and [prepares
  five bitplanes](firmware/rows.h) for the next row address.
- [PRU0](firmware/scan.c) alternates between two 2.5 KiB sets of GPIO
  words in its local RAM. While blanked it clocks every column, writing
  only the data lines that change after the first column. It exposes for
  1, 2, 4, 8 and 16 microseconds. Each row has 312.5 microseconds at
  200 Hz and 208.3 microseconds at 300 Hz.
  Preparation overlaps scanning; extra wait time is spent in darkness.

The launcher reports timing and restores the previous firmware selections
with both PRUs stopped. Keep sending frames even for still images: the
scanner blanks after two seconds without a new upload.

## Visual lab

Two 64x32 panels make a 64x64 display. The [lab](experiments/pins/)
runs directly on PRU0 using the original board's Cape Universal setup,
TI compiler and PRU support package. It expects the GPIOs configured by
the original startup script. Leave the wiring alone during a run.

On that board, from `experiments/pins`:

```sh
sudo systemctl stop nerve.service
make pins.out lab
sh run.sh pins
```

Count the red bars on each panel to identify its socket. After a dark
pause, compare the wide center bar to the two narrow outer bars. The
brighter pattern identifies the latch: holding output enable high blanks
the panel, while holding the latch high leaves the same pixels visible.

| Brighter pattern | Latch | Output enable |
| --- | --- | --- |
| Wide center bar | P9-12 | P8-26 |
| Two outer bars | P8-26 | P9-12 |

Our display showed one bar on the left (J1), two on the right (J2),
then a brighter center. The color experiments use that mapping, which
agrees with the [Octoscroller v1 pin map](archive/cmd/mkmap/fpp-octo.json).
The [original firmware](archive/pru/nerve.c) names the controls in reverse.
If the mapping differs or the result is unclear, stop here.

### Color and timing

Run one command at a time. For `smooth`, `fade` and `pulse`, the last
argument is the shortest programmed delay in ns: `125`, `250` (default),
`500`, or `1000`. Actual light output also depends on GPIO and panel timing.

| Command | What to watch for in the red, green, blue and white bands |
| --- | --- |
| `sh run.sh smooth 1000` | Our starting point for animation: a 30-second fade with dithering across both panels. |
| `sh run.sh pair` | Compare dithered 250 ns and 1000 ns steps on each panel at the same target brightness. The 250 ns half stays lit for two extra seconds at the end. |
| `sh run.sh fade 1000` | One half of each panel rounds to whole steps. The other spreads the fractional light over pixels and refreshes. Look for steps and shimmer. |
| `sh run.sh pulse 250` | A 2:1 brightness reference, then a dark pause. Compare four long pulses to 32 short pulses of equal total commanded time. The halves swap in each phase. |

Each run blanks the display and leaves PRU0 stopped with `nerve-fw`
selected. The old service remains enabled at boot.

### What to keep for animation

Use **1000 ns with dithering** as the starting point on these panels.
At 1000 ns the rounded fade stepped visibly. Dithering made the fade
much smoother, with some shimmer near the bright end of the comparison.

Both full-panel dithered fades looked good, but the 1000 ns run was
brighter: it ramps to 16 microseconds per refresh, compared with 4 for
the 250 ns run. In `pair`, both halves share a seven-plane refresh cycle
and the same 16-microsecond peak. The 250 ns half, which also uses the
two shortest exposures, looked glitchy on the repeat. The cause is open.

The [standard fade](experiments/pins/color.c) uses five bitplanes with exposure
weights 1, 2, 4, 8 and 16. It exercises just the low end, from zero to
16 units with eight fractional bits. A 16x16 patch spreads its rounding
errors across 256 starting phases. The phases advance **every display
refresh**, even when the requested color stays the same.

For animation, keep the artwork's high-precision RGB values separate
from the GPIO words used for display. The scan engine needs to keep
dithering between artwork updates. Replaying a single rounded frame
would freeze the dither pattern. Shift and latch with the LEDs blanked
so time spent preparing data doesn't add light to a row.

## Wiring notes

Shut down the BeagleBone and disconnect power from both board and panels
before changing any wiring. Record the cape revision, panel model, input
connector and power supply rating so we can change one thing at a time.

P9-41 and P9-42 each connect to two processor pads. When using GPIO116
and GPIO114 for panel data, leave GPIO20 and GPIO7 as inputs. The lab
launcher does this; rebooting restores the old service's conflicting
output settings.

## Archive

The [original project](archive/) is preserved as it was at `3ce5fcc`.
Its firmware, Go programs, and deployment scripts are historical references.
