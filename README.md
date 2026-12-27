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
Octoscroller cape. For now we're experimenting on the original Debian image.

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
