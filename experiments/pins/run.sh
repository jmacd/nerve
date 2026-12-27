#!/bin/sh
set -eu
cd "$(dirname "$0")"

fail() {
    echo "pins: $*" >&2
    exit 1
}

pru=/sys/class/remoteproc/remoteproc1
gpio=/sys/class/gpio
exec 9<"$pru/name"
flock -n 9 || fail "experiment already running"
[ "$#" -le 2 ] || fail "usage: sh run.sh [pins|pair|{pulse|fade|smooth} [125|250|500|1000]]"
mode=${1-pins}
width=${2-250}
case "$mode" in
    pins)
        [ "$#" -le 1 ] || fail "pins takes no pulse width"
        image=pins.out
        duration=13
        ;;
    pair)
        [ "$#" -eq 1 ] || fail "pair uses fixed widths of 250 and 1000 ns"
        image=pair-250.out
        duration=34
        ;;
    pulse|fade|smooth)
        case "$width" in
            125|250|500|1000) ;;
            *) fail "choose 125, 250, 500 or 1000 ns" ;;
        esac
        image=$mode-$width.out
        duration=18
        if [ "$mode" != pulse ]; then duration=32; fi
        ;;
    *) fail "choose pins, pair, pulse, fade or smooth" ;;
esac
[ -s "$image" ] || fail "run make $image first"
[ "$(cat "$pru/name")" = 4a334000.pru ] || fail "expected AM335x PRU0"
[ "$(cat "$pru/firmware")" = nerve-fw ] || fail "unexpected PRU0 firmware"
[ "$(systemctl show nerve.service -p ActiveState --value)" = inactive ] ||
    fail "stop nerve.service first"
[ "$(cat "$gpio/gpiochip0/label")" = gpio-0-31 ] || fail "unexpected GPIO layout"

# Use only the already configured Octoscroller outputs. Clear unused RGB
# lines too: the old PRU may have stopped halfway through a pixel.
rgb="66 67 69 23 68 26 27 65 22 86 87 88 30 50 31 48 3 5
     2 15 49 117 115 4 89 11 10 9 8 81 80 79 78 77 74 76
     75 73 72 70 114 71 113 112 111 110 14 116"
for n in 44 45 46 47 51 60 61 $rgb; do
    [ "$(cat "$gpio/gpio$n/direction")" = out ] || fail "GPIO$n isn't an output"
    [ "$(cat "$gpio/gpio$n/active_low")" = 0 ] || fail "GPIO$n polarity changed"
done
for n in 7 20; do
    echo in > "$gpio/gpio$n/direction"
    [ "$(cat "$gpio/gpio$n/direction")" = in ] || fail "GPIO$n must be an input"
done

blank() {
    case "$(cat "$pru/state")" in
        running) echo stop > "$pru/state" ;;
        offline) ;;
        *) fail "unexpected PRU0 state" ;;
    esac
    # Both high disables output for either latch/OE assignment.
    echo high > "$gpio/gpio61/direction"
    echo high > "$gpio/gpio60/direction"
}

fw=$(mktemp /lib/firmware/nerve-pins.XXXXXX)
trap 'rm -f "$fw"' EXIT
cat "$image" > "$fw"
trap 'exit 1' HUP INT TERM
trap 'blank; echo nerve-fw > "$pru/firmware"; rm -f "$fw"' EXIT
blank
for n in 44 45 46 47 51 $rgb; do
    echo 0 > "$gpio/gpio$n/value"
done
echo "${fw##*/}" > "$pru/firmware"
echo start > "$pru/state"
case "$mode" in
    pins) echo "Count red bars on each panel. After a dark pause, compare the center to the two outer bars." ;;
    pair) echo "Matched 30-second fade. The 250 ns half stays lit for two extra seconds." ;;
    pulse) echo "2:1 reference, pause, then 4 x $((8 * width)) ns vs 32 x $width ns. Halves swap in each phase." ;;
    fade) echo "30-second fade: rounding vs dithering at $width ns. Look for steps, shimmer and color shifts." ;;
    smooth) echo "30-second fade: both halves dithered at $width ns. Watch the shadows and the final few seconds." ;;
esac
sleep "$duration"
