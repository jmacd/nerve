#!/bin/sh
# Run on the build host. The board supplies clpru and py-uio.
set -eu

if [ "$#" -ne 1 ] || [ -z "$1" ]; then
    echo "usage: sh experiments/uio/deploy.sh user@board" >&2
    exit 2
fi
board=$1
cd "$(dirname "$0")/../.."

tmp=$(mktemp -d)
cleanup() {
    rm -f "$tmp/frames" "$tmp/gradient" "$tmp/lab" "$tmp/bundle.tar.gz"
    rmdir "$tmp"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

export GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0
go build -trimpath -o "$tmp/frames" ./experiments/uio/host
go build -trimpath -o "$tmp/" ./cmd/gradient ./cmd/lab
COPYFILE_DISABLE=1 tar --format=ustar --no-xattrs -czf "$tmp/bundle.tar.gz" \
    firmware/pipeline.h firmware/rows.h firmware/slots.cmd firmware/scan.c \
    experiments/uio/Makefile experiments/uio/run.py experiments/uio/panel_pins.py \
    experiments/uio/mailbox.h experiments/uio/timer.h experiments/uio/verify.c \
    experiments/uio/produce.c experiments/uio/consume.c \
    -C "$tmp" frames gradient lab

ssh -T -- "$board" '
    set -eu
    umask 077
    cd "$HOME"
    if ! grep -Fxq -z ti,am335x-bone-black /proc/device-tree/compatible || [ "$(uname -m)" != armv7l ]; then
        echo "Expected an AM335x BeagleBone Black running armhf" >&2
        exit 1
    fi
    if [ ! -c /dev/uio/pruss/module ]; then
        echo "Missing PRUSS UIO device. Check the image and UIO overlay before deploying." >&2
        exit 1
    fi
    for tool in make python3 tar; do
        command -v "$tool" >/dev/null || { echo "Missing $tool on the board" >&2; exit 1; }
    done
    echo "Deploying to $(hostname) on $(uname -r)"
    n=1
    while :; do
        dir=$(printf "nerve-uio-%04d" "$n")
        if [ ! -e "$dir" ] && [ ! -L "$dir" ]; then break; fi
        n=$((n+1))
    done
    mkdir "$dir"
    echo "Building in $HOME/$dir"
    cd "$dir"
    tar -xzf -
    mv frames gradient lab experiments/uio/
    cd experiments/uio
    make -s firmware
    make -s run
    make -s pipeline
    echo "GPIO-free checks passed. Installed in $PWD"
    if ! make -s pins; then
        echo "GPIOs not ready. If HDMI is active, set disable_uboot_overlay_video=1 in /boot/uEnv.txt and reboot." >&2
        echo "Recheck the same installation with: cd $PWD && make pins" >&2
        exit 1
    fi
' < "$tmp/bundle.tar.gz"
