// PRU1 local RAM, visible to the ARM at PRUSS offset 0x3f00.
#include <stdint.h>

static volatile uint32_t *const cycles = (volatile uint32_t *)0x2400c;

volatile struct {
  uint32_t ddr, published, checked, badPixel, copyCycles;
  uint32_t refreshes, late, maxRow, maxPrep, prepared, prepCycles, fault;
} box __attribute__((location(0x1f00)));
