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
Octoscroller cape, starting from a reproducible Debian installation.

## Lessons from the original hardware

Two 64x32 panels worked as a 64x64 display. The cape drives eight outputs
in parallel. Reliable operation with all eight remains an open question.

Before driving the panels:

- Verify latch and output enable on the physical cape. The [original
  firmware](archive/pru/nerve.c) and the [Octoscroller v1 pin map](archive/cmd/mkmap/fpp-octo.json)
  disagree about P9-12 and P8-26.
- P9-41 and P9-42 each connect to two processor pads. When using GPIO116
  and GPIO114 for panel data, leave GPIO20 and GPIO7 as inputs. The old
  startup script configured both sides as outputs.

## Archive

The [original project](archive/) is preserved as it was at `3ce5fcc`.
Its firmware, Go programs, and deployment scripts are historical references.
