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

## Lessons from the original hardware

Two 64x32 panels worked as a 64x64 display. The cape drives eight outputs
in parallel. Reliable operation with all eight remains an open question.

Shut down the BeagleBone and disconnect power from both the board and
panels before changing any wiring. Start with one known-good panel and
cable. Record the cape revision, panel model, input connector, and power
supply rating so we can change one thing at a time.

Before driving the panels:

- Verify latch and output enable on the physical cape. The [original
  firmware](archive/pru/nerve.c) and the [Octoscroller v1 pin map](archive/cmd/mkmap/fpp-octo.json)
  disagree about P9-12 and P8-26.
- P9-41 and P9-42 each connect to two processor pads. When using GPIO116
  and GPIO114 for panel data, leave GPIO20 and GPIO7 as inputs. The old
  startup script configured both sides as outputs.

## Experiment: identify the latch

The [pin experiment](experiments/pins/) uses PRU0 on the original board
with its existing Cape Universal GPIO setup. Watch the panels during the
experiment. From the experiment directory on the board, run `make`, stop
the old restart loop with `sudo systemctl stop nerve.service`, then run
`sh run.sh`. Leave the wiring alone.

Look for **red on J1** and **green on J3**. Count the vertical bars on
each panel:

| Pattern | Latch | Output enable |
| --- | --- | --- |
| One wide bar | P9-12 | P8-26 |
| Two narrow bars | P8-26 | P9-12 |

Each row starts black. The PRU shifts in one bar and pulses P9-12, clears
the row, then shifts in two bars and pulses P8-26. Only the latch can
make a new pattern visible. Darkness, both patterns, or disagreement
between panels is inconclusive.

After about 12 seconds the firmware blanks the panels. The launcher
leaves PRU0 stopped with `nerve-fw` selected. The original service stays
enabled at boot, so a reboot will reapply its old GPIO settings.

## Archive

The [original project](archive/) is preserved as it was at `3ce5fcc`.
Its firmware, Go programs, and deployment scripts are historical references.
