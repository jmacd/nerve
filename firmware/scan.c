// PRU0 is the only writer of the panel GPIOs.
#include "pipeline.h"
#ifdef UIO
#include "timer.h"
#define ELAPSED TIMER0->cycle
#else
#include <am335x/pru_cfg.h>
#include <am335x/pru_ctrl.h>
#define ELAPSED PRU0_CTRL.CYCLE
#endif

#pragma DATA_SECTION(pipe, ".pipeline")
static volatile Pipeline pipe;

static volatile uint32_t *const gpio0 = (volatile uint32_t *)0x44e07000;
static volatile uint32_t *const gpio1 = (volatile uint32_t *)0x4804c000;
static volatile uint32_t *const gpio2 = (volatile uint32_t *)0x481ac000;

#define DATAIN (0x138 / 4)
#define CLEAR (0x190 / 4)
#define SET (0x194 / 4)
#define CLOCK BIT(19)
#define ADDRESS (15u << 12)
#define LATCH BIT(28)
#define BLANK BIT(29)
#define DATA0 (BIT(22) | BIT(23) | BIT(26) | BIT(27))
#define DATA2 (BIT(1) | BIT(2) | BIT(3) | BIT(4) | BIT(5) | BIT(22) | BIT(23) | BIT(24))

#ifndef REFRESH_HZ
#define REFRESH_HZ 200
#endif
#define ROW_CYCLES ((200000000u + ROWS * REFRESH_HZ / 2) / (ROWS * REFRESH_HZ))

#ifdef STRESS
// Force both SET and CLEAR on each data bank at every clock. Leave OE
// high, but keep the GPIO write and exposure delay in the timing budget.
static volatile Pixel alternating[CLOCKS];
#endif
#if defined(STRESS) || (defined(UIO) && !defined(UIO_VISIBLE))
#define ENABLE_MASK 0u
#elif defined(UIO_VISIBLE)
// Last word of PRU0 local RAM, above the two row slots. The launcher
// requests a stop while both cores are still running.
volatile uint32_t stop_requested __attribute__((location(0x1ffc)));
#define ENABLE_MASK enableMask
#else
#define ENABLE_MASK BLANK
#endif

static void shift(const volatile Pixel *pixels) {
  unsigned x;
#ifdef STRESS
  pixels = alternating;
#endif
  // The first clock must establish every data line. Thereafter only
  // write a bank when at least one of its lines needs that transition.
  uint32_t high0 = DATA0, high2 = DATA2;
  uint32_t low0 = DATA0, low2 = DATA2;
  for (x = 0; x < CLOCKS; x++) {
    uint32_t a = pixels[x].bank0 & DATA0;
    uint32_t b = pixels[x].bank2 & DATA2;
    uint32_t clear0 = high0 & ~a, clear2 = high2 & ~b;
    uint32_t set0 = low0 & a, set2 = low2 & b;
    if (clear0) gpio0[CLEAR] = clear0;
    if (clear2) gpio2[CLEAR] = clear2;
    if (set0) gpio0[SET] = set0;
    if (set2) gpio2[SET] = set2;
    high0 = a;
    high2 = b;
    low0 = DATA0 ^ a;
    low2 = DATA2 ^ b;
    __delay_cycles(10);
    gpio1[SET] = CLOCK;
    __delay_cycles(10);
    gpio1[CLEAR] = CLOCK;
    __delay_cycles(10);
  }
  gpio1[SET] = LATCH;
  __delay_cycles(40);
  gpio1[CLEAR] = LATCH;
  __delay_cycles(40);
}

// No memory reads, polling or row preparation while the LEDs are enabled.
#define DISPLAY(n) do {                         \
  shift(row->plane[n]);                         \
  gpio1[CLEAR] = ENABLE_MASK;                   \
  __delay_cycles(200u << (n));                  \
  gpio1[SET] = BLANK;                           \
  __delay_cycles(40);                           \
} while (0)

static void reset_timer(void) {
#ifdef UIO
  restartTimer(TIMER0);
#else
  PRU0_CTRL.CTRL_bit.CTR_EN = 0;
  PRU0_CTRL.CYCLE = 0;
  PRU0_CTRL.CTRL_bit.CTR_EN = 1;
#endif
}

#ifdef UIO
// With the input receivers enabled, DATAIN samples the pads, not the
// output register. The longest blanked exposure lets the levels settle.
static uint32_t check_pads(const volatile OutputRow *row, unsigned address) {
#ifdef STRESS
  const volatile Pixel *last = &alternating[CLOCKS - 1];
#else
  const volatile Pixel *last = &row->plane[PLANES - 1][CLOCKS - 1];
#endif
  if ((gpio1[DATAIN] & (BLANK | ADDRESS | LATCH | CLOCK)) != (BLANK | (address << 12)))
    return 5;
  if ((gpio0[DATAIN] & DATA0) != last->bank0) return 6;
  if ((gpio2[DATAIN] & DATA2) != last->bank2) return 7;
  return 0;
}
#endif

int main(void) {
  uint32_t next = 0, frame = 0, idle = 0;
#ifdef UIO_VISIBLE
  uint32_t enableMask = 0;
#endif
#ifndef UIO
  CT_CFG.SYSCFG_bit.STANDBY_INIT = 0;
#endif
  gpio1[SET] = BLANK;
  gpio1[CLEAR] = LATCH | CLOCK;
#ifdef STRESS
  {
    unsigned x;
    for (x = 0; x < CLOCKS; x++) {
      uint32_t mask = (x & 1) ? 0x55555555u : 0xaaaaaaaau;
      alternating[x].bank0 = mask & DATA0;
      alternating[x].bank2 = mask & DATA2;
    }
  }
#endif
  pipe.produced = pipe.consumed = pipe.shown = 0;
  pipe.late = pipe.maxRow = pipe.fault = 0;

  // The launcher starts PRU0 before PRU1. Stay blank until the first upload.
  while (!pipe.produced) {
#ifdef UIO_VISIBLE
    if (stop_requested) __halt();
#endif
#ifdef UIO
    if (ELAPSED >= 200000000u) {
      pipe.fault = 1;
      __halt();
    }
#endif
  }
  for (;;) {
    const volatile OutputRow *row = &pipe.slot[next & 1];
    unsigned address = next % ROWS;
    uint32_t cycles;
#ifdef UIO_VISIBLE
    if (stop_requested) break;
#endif
    reset_timer();
    while (next == pipe.produced && ELAPSED < 20000000u) {}
    if (next == pipe.produced) {
      pipe.fault = 1; // No new row for 100 ms.
      break;
    }
    if (address == 0) {
      if (row->frame != frame) idle = 0;
      frame = row->frame;
#ifdef UIO_VISIBLE
      // Both players wait for a complete black frame before submitting art.
      enableMask = pipe.shown && frame > 1 ? BLANK : 0;
#endif
    }
    if (row->frame != frame) {
      pipe.fault = 2; // Never scan a torn frame.
      break;
    }
    gpio1[CLEAR] = ADDRESS;
    gpio1[SET] = address << 12;
    DISPLAY(0);
    DISPLAY(1);
    DISPLAY(2);
    DISPLAY(3);
    DISPLAY(4);
#ifdef UIO
    pipe.fault = check_pads(row, address);
    if (pipe.fault) break;
#endif

    pipe.consumed = ++next;
    cycles = ELAPSED;
    if (cycles > pipe.maxRow) pipe.maxRow = cycles;
    if (cycles > ROW_CYCLES) pipe.late++;
    if (address == ROWS - 1) pipe.shown = frame;
    while (ELAPSED < ROW_CYCLES) {}
    idle += ELAPSED;
    if (idle >= 400000000u) {
      pipe.fault = 3; // No new artwork for two seconds.
      break;
    }
  }
  gpio1[SET] = BLANK;
  __halt();
}
