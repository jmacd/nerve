// PRU1 only. Read the same 16 RGB16 rows as prepare.c, without scanning.
#include "pipeline.h"
#include "mailbox.h"
#include "timer.h"
#include <string.h>

static InputRow input;

static uint32_t verify(const Frame *frame, uint32_t sequence) {
  unsigned row, y, lane;
  uint32_t copied = 0;
  for (row = 0; row < ROWS; row++) {
    uint32_t start = TIMER1->cycle;
    memcpy(&input, &frame->row[row], sizeof(input));
    copied += TIMER1->cycle - start;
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
    uint32_t start = TIMER1->cycle;
    while (box.published != sequence) {
      if (TIMER1->cycle - start >= 200000000u) __halt();
    }
    box.badPixel = verify(&banks[sequence & 1], sequence);
    box.checked = sequence++;
    if (box.badPixel) __halt();
  }
}
