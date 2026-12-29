// PRU0 checks the five bitplanes instead of driving any pins.
#include "pipeline.h"

#pragma DATA_SECTION(pipe, ".pipeline")
static volatile Pipeline pipe;
static volatile uint32_t *const cycles = (volatile uint32_t *)0x2200c;
#define ROW_CYCLES (200000000u / (200 * ROWS))

static void fail(uint32_t fault) {
  pipe.fault = fault;
  __halt();
}

// Each input has a half-step remainder. Lanes 0 and 2 start half a
// cycle away from 1 and 3, so the two groups trade the extra step on
// every refresh, including repeats of the same artwork frame.
static void check(const volatile OutputRow *row, unsigned address, unsigned scan) {
  const uint32_t even0 = BIT(22) | BIT(27), odd0 = BIT(23) | BIT(26);
  const uint32_t even2 = BIT(1) | BIT(2) | BIT(3) | BIT(5);
  const uint32_t odd2 = BIT(4) | BIT(22) | BIT(23) | BIT(24);
  unsigned base = row->frame & 15;
  unsigned bit, x;
  for (bit = 0; bit < PLANES; bit++) {
    uint32_t low = (base & BIT(bit)) ? ~0u : 0;
    uint32_t high = ((base + 1) & BIT(bit)) ? ~0u : 0;
    for (x = 0; x < CLOCKS; x++) {
      const volatile Pixel *p = &row->plane[bit][x];
      unsigned carry = (149 * x + address * 16 + scan * 128) & 128;
      uint32_t even = carry ? high : low;
      uint32_t odd = carry ? low : high;
      if (p->bank0 != ((even & even0) | (odd & odd0)) ||
          p->bank2 != ((even & even2) | (odd & odd2)))
        fail(0x10000u + address * CLOCKS + x);
    }
  }
}

int main(void) {
  uint32_t next = 0, frame = 0, changed = *cycles;
  pipe.produced = pipe.consumed = pipe.shown = 0;
  pipe.late = pipe.maxRow = pipe.fault = 0;
  while (!pipe.produced) {
    if (*cycles - changed >= 200000000u) fail(1);
  }
  for (;;) {
    const volatile OutputRow *row = &pipe.slot[next & 1];
    unsigned address = next % ROWS;
    uint32_t start = *cycles, elapsed;
    while (next == pipe.produced) {
      if (*cycles - start >= 20000000u) fail(1);
    }
    if (!address && row->frame == frame + 1) {
      frame++;
      changed = start;
    }
    if (!frame || row->frame != frame) fail(2);
    if (start - changed >= 400000000u) fail(3);
    check(row, address, next / ROWS);
    elapsed = *cycles - start;
    if (elapsed > pipe.maxRow) pipe.maxRow = elapsed;
    if (elapsed > ROW_CYCLES) pipe.late++;
    while (*cycles - start < ROW_CYCLES) {}
    pipe.consumed = ++next;
    if (address == ROWS - 1) pipe.shown = frame;
  }
}
