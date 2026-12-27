#!/bin/sh
set -eu
cd "$(dirname "$0")"

fail() {
    echo "pins: $*" >&2
    exit 1
}

pru=/sys/class/remoteproc/remoteproc1
gpio=/sys/class/gpio
exec 9<run.sh
flock -n 9 || fail "experiment already running"
[ -s pins.out ] || fail "run make first"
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
    echo high > "$gpio/gpio60/direction"
    echo high > "$gpio/gpio61/direction"
}

fw=$(mktemp /lib/firmware/nerve-pins.XXXXXX)
trap 'rm -f "$fw"' EXIT
cat pins.out > "$fw"
trap 'exit 1' HUP INT TERM
trap 'blank; echo nerve-fw > "$pru/firmware"; rm -f "$fw"' EXIT
blank
for n in 44 45 46 47 51 $rgb; do
    echo 0 > "$gpio/gpio$n/value"
done
echo "${fw##*/}" > "$pru/firmware"
echo start > "$pru/state"
echo "Look for one or two vertical bars on each panel. J1 red, J3 green."
sleep 13
