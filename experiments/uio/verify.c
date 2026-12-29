// PRU1 only. Read the same 16 RGB16 rows as prepare.c, without scanning.
#include "pipeline.h"
#include <string.h>

static volatile uint32_t *const cycles = (volatile uint32_t *)0x2400c;
static InputRow input;

// PRU1 local RAM, visible to the ARM at PRUSS offset 0x3f00.
volatile struct {
  uint32_t ddr, published, checked, badPixel, copyCycles;
} box __attribute__((location(0x1f00)));

static uint32_t verify(const Frame *frame, uint32_t sequence) {
  unsigned row, y, lane;
  uint32_t copied = 0;
  for (row = 0; row < ROWS; row++) {
    uint32_t start = *cycles;
    memcpy(&input, &frame->row[row], sizeof(input));
    copied += *cycles - start;
    for (y = 0; y < CLOCKS; y++) {
      for (lane = 0; lane < LANES; lane++) {
        const RGB *p = &input.column[y].lane[lane];
        unsigned x = lane * ROWS + row;
        uint16_t r = sequence * 7919u + y * CLOCKS + x;
        if (p->r != r || p->g != (uint16_t)~r || p->b != (r ^ 0xa55au))
          return 1 + y * CLOCKS + x;
      }
    }
  }
  box.copyCycles = copied;
  return 0;
}

int main(void) {
  const Frame *banks = (const Frame *)box.ddr;
  uint32_t sequence = 1;
  for (;;) {
    uint32_t start = *cycles;
    while (box.published != sequence) {
      if (*cycles - start >= 200000000u) __halt();
    }
    box.badPixel = verify(&banks[sequence & 1], sequence);
    box.checked = sequence++;
    if (box.badPixel) __halt();
  }
}
