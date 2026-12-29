# Playing and calibrating Nerve

The Launch Control XL plugs into the BeagleBone Black. Use the top row
of pads to choose what to look at, the bottom row to choose what to
adjust, and the faders to tune the whole display. Only device calibration
goes into the saved file. You can tune on a still field and use those
settings for a completely different animation.

## Start here

On Debian 13, follow [Visible playback](README.md#visible-playback-on-debian-13)
through the layout check first. From `experiments/uio`, use
`NERVE_MIDI=/dev/snd/midiC1D0 make visible-lab` with your device and
`make visible-play` for saved calibration. Omitting `visible-` keeps
the panels dark.

On the original 5.10 installation, follow
[Build and run a new copy](README.md#build-and-run-a-new-copy),
including the pin setup after a reboot. On the BeagleBone:

```sh
cd ~/nerve-display
amidi -l
ls -l /dev/snd/midi*
sh run.sh dark
NERVE_MIDI=/dev/snd/midiC1D0 sh run.sh lab
```

Use the device corresponding to **Launch Control XL MIDI 1**. For
example, `hw:1,0,0` is `/dev/snd/midiC1D0`. The lab needs read and write
access for controls and LEDs. It selects User template 1 and expects
the original channel 1 mappings. For an SSH session use `ssh -t` so
Ctrl-C reaches the player.

The lab starts with a steady purple field. With no file yet, calibration
is neutral. Press **Mute** to blank or unblank. **Ctrl-C** stops playback,
blanks the panels and stops the PRUs. For a timed session, add
`NERVE_DURATION=5m` before `sh`. Start at the default 200 Hz. Leave
profiling off, pipelining on and `NERVE_FPS` at 20 for the first session.

## Finding a control

Count columns from the left. The selected top pad is green; the active
knob page is amber on the bottom row. A dark knob has no assignment.
A dim green knob is available. Turn it slowly:

| Indication | What to do |
| --- | --- |
| Amber | Increase toward the remembered position. |
| Red | Decrease toward the remembered position. |
| Bright green | The control has picked up the value. You're editing it. |

Each fader briefly borrows the top pad above it for the same indication.
This **pickup** keeps knobs from jumping to their physical positions
when you change pages. A control at an endpoint may need to travel
all the way to that end first. The terminal also prints the pickup
number on first movement.

## Top pads: patterns

Each pattern remembers its own settings until the program stops. Change
patterns while staying on a calibration page to check your work.

| Pad | `NERVE_PATTERN` | What to look at | Top knob 2 on page 1 |
| --- | --- | --- | --- |
| 1 | `solid` | Uniformity and white balance | Unused |
| 2 | `ramp` | Steps in a gradient | Horizontal through diagonal to vertical |
| 3 | `fade` | The first light above black | 2 to 58 seconds each way; center is 30 |
| 4 | `lanes` | Paired HUB75 lines | Both halves, left halves, right halves |
| 5 | `checks` | Edges, bleed and panel alignment | Checker size, 1 to 16 pixels |
| 6 | `wave` | A moving ribbon of light | Number of waves |
| 7 | `spirals` | Two flowing color fields | Second spiral speed |
| 8 | `clouds` | A slowly moving interference pattern | Spatial frequency |

## Bottom pads: four knob pages and four actions

| Pad | Function |
| --- | --- |
| 1 | **Pattern.** On all but spirals, the three knobs in column 1 set Okhsl hue, saturation and lightness, top to bottom. |
| 2 | **Exposure.** Set the same color numerically with columns 1, 2 and 3 for R, G and B. Spirals has its own palettes, so this page is dark there. |
| 3 | **Strip trim.** Each column controls one eight-pixel vertical strip. Top row red, middle green, bottom blue. Center is unity; range 0.75 to 1.25. |
| 4 | **Fine trim.** Center recalls each strip gain as it was when you entered the page. Turn either way by up to 0.025, within the same limits. Press again to recenter. |
| 5 | **Freeze.** Toggle the animation clock. Color controls and panel dithering stay live. |
| 6 | **Neutral.** Hold to bypass the entire correction, including master brightness. Release to return. |
| 7 | **Saved.** Hold to see the last saved correction on the current image. Initially this is neutral. |
| 8 | **Inspect / save.** Tap for values in the terminal. Hold for two seconds, then release when green to save. Red means unsaved changes. Record Arm does the same thing. |

**Device** resets the working correction to neutral. **Solo** restores
the last saved correction. Neither writes the file. After either action,
pick up the faders and trim knobs again.

For **spirals** on page 1, columns 1 and 2 control the two ribbons.
Turn the top knobs through center to stop and reverse rotation. The
middle knobs set twist and the bottom knobs set hue. Top knobs 3 and 4
set warp, and top knob 5 crossfades between the fields.

### Dialing in a fraction of a microsecond

On page 2, each knob has 16 positions, numbered 0 through 15. At 200 Hz
with neutral calibration, a column's three knobs add up to the requested
average exposure for that color:

```
top + middle / 16 + bottom / 256   microseconds per scan
```

Try solid purple. The initial red column reads `(3, 0, 0)`, green
`(0, 0, 0)`, blue `(6, 0, 0)`. Tap bottom pad 8 to check the source
values. Try `(2, 4, 0)` for red and `(4, 8, 0)` for blue: 2.25 and 4.5 us.
The PRUs distribute the fractions across refreshes. To explore the
darkest levels, leave the top two knobs at zero and turn the bottom one.
At matched 300 Hz the same numbers request two thirds as much light per
scan. Keep the refresh rate fixed while comparing corrections.

## Faders

| Fader | Range | Neutral | Saved |
| --- | --- | --- | --- |
| 1 | Master brightness, 0 to 1 | Top | Yes |
| 2, 3, 4 | Red, green, blue gain, 0.5 to 1.5 | Center | Yes |
| 5 | Saturation, grayscale to 2x | Center | Yes |
| 6 | Gamma exponent, 0.5 to 2 | Center | Yes |
| 7 | Animation speed, stopped to 2x | Center | No |
| 8 | Smoothing time, immediate to 1 second | Center is 120 ms | No |

## A first calibration

1. **Set the room level.** Select solid, then exposure. Set all three
   colors to `(3, 0, 0)` for a dim gray. Pick up fader 1 at the top and
   lower it to a comfortable level. Use dim fields when holding Neutral:
   bypassing calibration can raise brightness.
2. **Balance gray.** Use faders 2-4. If gray looks too blue, lower blue
   slightly. Check several levels on the ramp. Leave saturation and
   gamma at center for now.
3. **Compare strips.** The first four knob columns on page 3 correspond
   to J1; the last four to J2. Check gray and each primary separately.
   If a strip is consistently brighter, reduce the appropriate gain
   slightly. Use page 4 for small corrections. If only moving artwork
   shows bands, leave flat fields alone and investigate timing separately.
4. **Tune the shadows.** Watch the fade. Raising fader 6 darkens the
   midtones; lowering it lifts them. Check the ramp for lost detail.
   Watch the spirals while adjusting saturation. Gains above unity can
   clip the brightest colors.
5. **Compare and save.** Freeze a frame with pad 5. Hold pad 7 to
   compare with the saved calibration. Release, let the controls settle,
   then hold pad 8 until green and release. Look for `saved calibration`
   in the terminal. Saving writes the target settings, even during a
   transition. A temporary bypass, blackout or freeze is never saved.

## Use the calibration in production

The default file on the BBB is `~/.config/nerve/calibration.json`
(`$XDG_CONFIG_HOME/nerve/calibration.json` when configured). The lab
loads it at startup and replaces it atomically on an explicit save.
Set `NERVE_CALIBRATION` to an absolute path to keep separate setups.
Back up a favorite before experimenting.

```sh
# After leaving the lab, play indefinitely without a MIDI controller.
NERVE_PATTERN=spirals sh run.sh play

# A short controller-free run with different artwork.
NERVE_PATTERN=clouds NERVE_DURATION=30s sh run.sh play

# Apply the same correction to the original timed demo.
NERVE_CALIBRATION="$HOME/.config/nerve/calibration.json" sh run.sh gradient
```

`play` requires a valid saved calibration. The original demos use neutral
output unless `NERVE_CALIBRATION` is supplied. The JSON contains a format
version, brightness, RGB gains, saturation, gamma and eight RGB trim
triples. Pattern, color choices, speed, smoothing, controller state and
PRU settings stay out of it.

For new Go artwork, load with `display.LoadCalibration(path)` and call
`d.SetCalibration(c)` on the open display, checking both errors. Keep
drawing linear RGB16 as usual. The display adjusts saturation around
linear luminance, applies gamma, then multiplies by brightness, channel
gain and strip gain as it packs the frame. The artwork buffer stays
unchanged, so sending a still repeatedly applies the correction once.

## If a control doesn't respond

Check that the lab selected User 1. These are the channel 1 assignments,
in decimal, for the original Launch Control XL:

| Controls, left to right | MIDI messages |
| --- | --- |
| Top, middle, bottom knobs | CC 13-20, 29-36, 49-56 |
| Faders | CC 77-84 |
| Top pads | Notes 41-44, 57-60 |
| Bottom pads | Notes 73-76, 89-92 |
| Device, Mute, Solo, Record Arm | Notes 105-108 |

Use momentary pads: a positive note-on on press, then note-off or
zero velocity on release. If the terminal shows a pickup number, cross
that value. If it shows no events, stop the lab before using
`amidi -p hw:1,0,0 -d` to inspect the messages. Press Ctrl-C when done.
