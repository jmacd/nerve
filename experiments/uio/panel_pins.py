"""Claim the 19 Octoscroller J1/J2 lines, blanking before and after scanning."""

from contextlib import ExitStack, contextmanager
from pathlib import Path

import gpiod
from gpiod.line import Direction, Value


# GPIO bit -> AM335x control module pad offset. gpiochip numbers and
# labels follow probe order on this kernel, not the hardware bank number.
CONTROL = "4804c000.gpio"
OE = 29
PADS = {
    CONTROL: {12: 0x830, 13: 0x834, 14: 0x838, 15: 0x83c,
              19: 0x84c, 28: 0x878, OE: 0x87c},
    "44e07000.gpio": {22: 0x820, 23: 0x824, 26: 0x828, 27: 0x82c},
    "481ac000.gpio": {1: 0x88c, 2: 0x890, 3: 0x894, 4: 0x898, 5: 0x89c,
                      22: 0x8e0, 23: 0x8e4, 24: 0x8e8},
}
# P9-41 and P9-42 each join two pads. Neither channel uses them.
PAIRED = {
    "44e07000.gpio": {7: 0x964, 20: 0x9b4},
    "481ae000.gpio": {18: 0x9a0, 20: 0x9a8},
}


def check_pins(*, reclaim=False):
    pinctrl = Path("/sys/kernel/debug/pinctrl/44e10800.pinmux-pinctrl-single")
    pads = {}
    for line in (pinctrl / "pins").read_text().splitlines():
        if line.startswith("pin "):
            address, config = line.split()[-3:-1]
            pads[int(address, 16) - 0x44e10000] = int(config, 16)
    unclaimed = {int(line.split()[1]) for line in (pinctrl / "pinmux-pins").read_text().splitlines()
                 if line.startswith("pin ") and "(MUX UNCLAIMED)" in line}
    chips = {path.resolve().parent.name: f"/dev/{path.name}"
             for path in Path("/sys/bus/gpio/devices").glob("gpiochip*")}
    for bank, lines in (*PADS.items(), *PAIRED.items()):
        with gpiod.Chip(chips[bank]) as chip:
            for bit, pad in lines.items():
                # Require mode 7 with input receiver enabled for DATAIN.
                if (pad - 0x800) // 4 not in unclaimed or pads[pad] & 0x27 != 0x27:
                    raise RuntimeError(f"pad {pad:#x} unavailable for GPIO; check the HDMI overlay")
                info = chip.get_line_info(bit)
                if info.used:
                    raise RuntimeError(f"{bank} bit {bit} in use by {info.consumer}")
                if info.direction != Direction.INPUT and (not reclaim or bit in PAIRED.get(bank, ())):
                    raise RuntimeError(f"{bank} bit {bit} must be an input")
    if pads[PADS[CONTROL][OE]] & 0x18 != 0x10:
        raise RuntimeError("P8-26 must have a pull-up to keep OE high when released")
    return chips


@contextmanager
def panel_pins():
    # A closed GPIO descriptor can leave an output behind. Claim only
    # unowned lines and set their initial levels in the request itself.
    chips = check_pins(reclaim=True)
    with ExitStack() as stack:
        def claim(bank, bits, value):
            settings = gpiod.LineSettings(direction=Direction.OUTPUT, output_value=value)
            req = stack.enter_context(gpiod.request_lines(
                chips[bank], consumer="nerve", config={bits: settings}))
            stack.callback(req.reconfigure_lines, {bits: gpiod.LineSettings(direction=Direction.INPUT)})
            if req.get_values() != [value] * len(bits):
                raise RuntimeError(f"initial GPIO readback failed on {bank}")
            return req

        # Claim OE first and return it to its pull-up last, after both PRUs stop.
        oe = claim(CONTROL, (OE,), Value.ACTIVE)
        for bank, lines in PADS.items():
            bits = tuple(bit for bit in lines if (bank, bit) != (CONTROL, OE))
            claim(bank, bits, Value.INACTIVE)
        try:
            yield
        finally:
            oe.set_value(OE, Value.ACTIVE)
