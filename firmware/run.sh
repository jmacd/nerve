#!/bin/sh
set -eu
cd "$(dirname "$0")"

fail() {
    echo "gradient: $*" >&2
    exit 1
}

scanner=scan
program=gradient
case "$*" in
    dark|layout|purple|gradient|spirals) ;;
    stress) scanner=scan-stress; set -- dark ;;
    lab|play) program=lab ;;
    *) fail "usage: sh run.sh dark|stress|layout|purple|gradient|spirals|lab|play" ;;
esac
prepare=prepare
case "${NERVE_REFRESH:-200}:${NERVE_BRIGHT:-0}" in
    200:0) ;;
    300:0) scanner=$scanner-300; prepare=prepare-300 ;;
    300:1) scanner=$scanner-300 ;;
    *) fail "use NERVE_REFRESH=200 or 300; NERVE_BRIGHT=1 requires 300 Hz" ;;
esac
profile=${NERVE_PROFILE:-0}
case "$profile" in
    0) ;;
    1) prepare=$prepare-profile ;;
    *) fail "NERVE_PROFILE must be 0 or 1" ;;
esac
case "${NERVE_SEED:-original}" in
    original) ;;
    shuffle|zero) prepare=$prepare-$NERVE_SEED ;;
    *) fail "NERVE_SEED must be original, shuffle or zero" ;;
esac
pipeline=${NERVE_PIPELINE:-1}
case "$pipeline" in
    0|1) ;;
    *) fail "NERVE_PIPELINE must be 0 or 1" ;;
esac
fps=${NERVE_FPS:-20}
case "$fps" in
    0|[1-9]|[1-9][0-9]|1[0-9][0-9]|200) ;;
    *) fail "NERVE_FPS must be 0 (uncapped) or 1 to 200" ;;
esac
if [ "$program" = lab ]; then
    [ "$profile:$pipeline" = 0:1 ] && [ "$fps" -gt 0 ] ||
        fail "lab and play require pipelining, a positive frame rate and no profiling"
    if [ "$1" = lab ]; then
        [ -n "${NERVE_MIDI:-}" ] || fail "set NERVE_MIDI to the Launch Control XL device"
    fi
fi

scan=/sys/class/remoteproc/remoteproc1
prep=/sys/class/remoteproc/remoteproc2
gpio=/sys/class/gpio
exec 8<"$scan/name" 9<"$prep/name"
flock -n 8 || fail "PRU0 already in use"
flock -n 9 || fail "PRU1 already in use"
[ -s "$scanner.out" ] && [ -x "$program" ] || fail "build the firmware and $program first"
[ -s "$prepare.out" ] || fail "missing $prepare.out; run make seeds"
[ "$(systemctl show nerve.service -p ActiveState --value)" = inactive ] || fail "stop nerve.service first"
[ "$(cat "$scan/name")" = 4a334000.pru ] && [ "$(cat "$prep/name")" = 4a338000.pru ] ||
    fail "unexpected PRU layout"
for core in "$scan" "$prep"; do
    [ "$(cat "$core/state")" = offline ] || fail "$core must be offline"
done
[ ! -e /dev/rpmsg_pru31 ] || fail "RPMsg port 31 already in use"
old_scan=$(cat "$scan/firmware")
old_prep=$(cat "$prep/firmware")

[ "$(cat "$gpio/gpiochip0/label")" = gpio-0-31 ] || fail "unexpected GPIO layout"
for n in 7 20; do
    [ "$(cat "$gpio/gpio$n/direction")" = in ] || fail "GPIO$n must be an input"
done
lines="44 45 46 47 51 60 66 67 69 23 68 26 27 65 22 86 87 88"
for n in 61 $lines; do
    [ "$(cat "$gpio/gpio$n/direction")" = out ] || fail "GPIO$n must be an output"
    [ "$(cat "$gpio/gpio$n/active_low")" = 0 ] || fail "unexpected polarity on GPIO$n"
done

stop() {
    if [ "$(cat "$1/state")" != offline ]; then
        echo stop > "$1/state"
    fi
}

cleanup() {
    status=$?
    trap - EXIT HUP INT TERM
    stop "$scan" || status=1
    echo 1 > "$gpio/gpio61/value" || status=1
    stop "$prep" || status=1
    echo "$old_scan" > "$scan/firmware" || status=1
    echo "$old_prep" > "$prep/firmware" || status=1
    rm -f "$tmp/scan" "$tmp/prepare" || status=1
    rmdir "$tmp" || status=1
    exit "$status"
}

echo 1 > "$gpio/gpio61/value"
for n in $lines; do echo 0 > "$gpio/gpio$n/value"; done
tmp=$(mktemp -d /lib/firmware/nerve-gradient.XXXXXX)
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
cp "$scanner.out" "$tmp/scan"
cp "$prepare.out" "$tmp/prepare"
echo "${tmp##*/}/scan" > "$scan/firmware"
echo "${tmp##*/}/prepare" > "$prep/firmware"
echo start > "$scan/state"
echo start > "$prep/state"

tries=0
while [ ! -r /dev/rpmsg_pru31 ] || [ ! -w /dev/rpmsg_pru31 ]; do
    tries=$((tries + 1))
    [ "$tries" -lt 100 ] || fail "timed out waiting for /dev/rpmsg_pru31"
    sleep 0.05
done
if [ "$program" = lab ]; then
    ./lab -mode "$1" -fps "$fps" -duration "${NERVE_DURATION:-0}" ||
        fail "$1 exited with status $?"
else
    timeout -k 2 38 ./gradient -mode "$1" -fps "$fps" -profile="$profile" -pipeline="$pipeline" ||
        fail "animation exited with status $?"
fi
