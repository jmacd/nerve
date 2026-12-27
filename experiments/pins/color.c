// Octoscroller v1, J1 and J2. The two RGB lanes on each panel share CLK,
// latch, row address and active-low output enable.
#include <stdint.h>
#include <am335x/pru_cfg.h>
#include <am335x/pru_ctrl.h>

static volatile uint32_t *const gpio0 = (volatile uint32_t *)0x44e07000;
static volatile uint32_t *const gpio1 = (volatile uint32_t *)0x4804c000;
static volatile uint32_t *const gpio2 = (volatile uint32_t *)0x481ac000;

#define CLEAR (0x190 / 4)
#define SET (0x194 / 4)
#define BIT(n) (1u << (n))
#define CLOCK BIT(19)
#define ROWS (15u << 12)
#define LATCH BIT(28)
#define BLANK BIT(29)

typedef struct {
  uint32_t bank0;
  uint32_t bank2;
} Pixel;

// Four 16-column bands: red, green, blue, white. Each has four possible
// GPIO words: neither lane, first only, second only, or both.
static Pixel pixels[4][4];

static void palette(void) {
  unsigned band, lanes;
  for (band = 0; band < 4; band++) {
    for (lanes = 0; lanes < 4; lanes++) {
      Pixel *p = &pixels[band][lanes];
      p->bank0 = p->bank2 = 0;
      if (lanes & 1) {
        if (band == 0 || band == 3) {
          p->bank0 |= BIT(27);
          p->bank2 |= BIT(2);
        }
        if (band == 1 || band == 3) p->bank2 |= BIT(3) | BIT(1);
        if (band == 2 || band == 3) {
          p->bank0 |= BIT(22);
          p->bank2 |= BIT(5);
        }
      }
      if (lanes & 2) {
        if (band == 0 || band == 3) {
          p->bank0 |= BIT(23);
          p->bank2 |= BIT(22);
        }
        if (band == 1 || band == 3) p->bank2 |= BIT(4) | BIT(23);
        if (band == 2 || band == 3) {
          p->bank0 |= BIT(26);
          p->bank2 |= BIT(24);
        }
      }
    }
  }
}

// One byte per lane at each clock. Latch only while the panel is blank.
static uint16_t samples[64];

static void shift(unsigned plane) {
  unsigned x;
  for (x = 0; x < 64; x++) {
    unsigned pair = samples[x] >> plane;
    unsigned lanes = (pair & 1) | ((pair >> 7) & 2);
    Pixel p = pixels[x >> 4][lanes];
    gpio0[CLEAR] = pixels[3][3].bank0 & ~p.bank0;
    gpio2[CLEAR] = pixels[3][3].bank2 & ~p.bank2;
    gpio0[SET] = p.bank0;
    gpio2[SET] = p.bank2;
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

// 200 MHz PRU. These are commanded delays, not measured optical widths.
#define EXPOSE(weight) do {                    \
  gpio1[CLEAR] = BLANK;                        \
  __delay_cycles((UNIT_NS / 5) * (weight));    \
  gpio1[SET] = BLANK;                          \
  __delay_cycles(40);                          \
} while (0)

#ifdef PULSE
#define END_MS 17000u

static void frame(uint32_t ms) {
  unsigned row, x, i;
  unsigned reference = ms < 6000;
  unsigned swap = reference ? ms >= 3000 : ms >= 12000;
  if (!reference && ms < 7000) {
    __delay_cycles(200000);
    return;
  }
  // Use the same pulse width on both sides for the 2:1 reference. Then
  // compare equal total times, repeating each group four times for daylight.
  for (x = 0; x < 64; x++) samples[x] = swap ? 0x0102 : 0x0201;
  for (row = 0; row < 16; row++) {
    gpio1[CLEAR] = ROWS;
    gpio1[SET] = row << 12;
    shift(0);
    for (i = 0; i < 4; i++) {
      EXPOSE(8);
      __delay_cycles(200);
    }
    shift(1);
    if (reference) {
      for (i = 0; i < 2; i++) {
        EXPOSE(8);
        __delay_cycles(200);
      }
    } else {
      for (i = 0; i < 32; i++) {
        EXPOSE(1);
        __delay_cycles(200);
      }
    }
  }
}
#elif defined(FADE) || defined(SMOOTH) || defined(PAIR)
#ifdef PAIR
#define END_MS 33000u
#else
#define END_MS 31000u
#endif

static unsigned phase;

static unsigned dither(unsigned target, unsigned offset, unsigned rank) {
  return (target + ((offset + rank) & 255)) >> 8;
}

static void frame(uint32_t ms) {
  unsigned row, x;
  // Thirty seconds from black to 16 units. In PAIR a target unit is 1 us.
  uint32_t target = (ms < 30000u ? ms : 30000u) * (16u * 256u) / 30000u;
  for (row = 0; row < 16; row++) {
    gpio1[CLEAR] = ROWS;
    gpio1[SET] = row << 12;
    // Each 16x16 patch starts with all 256 possible residuals. Add the
    // fractional target once per refresh, keeping R/G/B in phase for white.
    for (x = 0; x < 64; x++) {
      unsigned rank = x * 149 + row * 16;
#ifdef FADE
      unsigned first = (target + 128) >> 8;
#else
      unsigned first = dither(target, phase, rank + 128);
#endif
#ifdef PAIR
      // Both lanes share the 250 ns schedule. Round the coarse lane in
      // 1 us units before converting it, so it skips the two low planes.
      unsigned second = dither(4 * target, 4 * phase, rank);
      first = ms < 31000u ? 4 * first : 0;
#else
      unsigned second = dither(target, phase, rank);
#endif
      samples[x] = first | (second << 8);
    }
    shift(0);
    EXPOSE(1);
    shift(1);
    EXPOSE(2);
    shift(2);
    EXPOSE(4);
    shift(3);
    EXPOSE(8);
    shift(4);
    EXPOSE(16);
#ifdef PAIR
    shift(5);
    EXPOSE(32);
    shift(6);
    EXPOSE(64);
#endif
  }
  phase = (phase + target) & 255;
}
#else
#error Select PULSE, FADE, SMOOTH or PAIR
#endif

int main(void) {
  uint32_t ms = 0, remainder = 0;
  unsigned count;
  CT_CFG.SYSCFG_bit.STANDBY_INIT = 0;
  gpio1[SET] = BLANK;
  gpio1[CLEAR] = CLOCK | LATCH;
  palette();
#ifndef PULSE
  phase = 0;
#endif
  // Reset each frame: the 32-bit cycle counter saturates after ~21 s.
  for (count = 0; ms < END_MS && count < 20000; count++) {
    PRU0_CTRL.CTRL_bit.CTR_EN = 0;
    PRU0_CTRL.CYCLE = 0;
    PRU0_CTRL.CTRL_bit.CTR_EN = 1;
    frame(ms);
    remainder += PRU0_CTRL.CYCLE;
    while (remainder >= 200000u) {
      remainder -= 200000u;
      ms++;
    }
  }
  gpio1[SET] = BLANK;
  __halt();
}
