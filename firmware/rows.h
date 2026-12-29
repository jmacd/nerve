// PRU1 row preparation shared by the RPMsg player and the UIO experiment.
#ifndef NERVE_ROWS_H
#define NERVE_ROWS_H

#include "pipeline.h"
#include <string.h>

static volatile Pipeline *const pipe = (volatile Pipeline *)0x2800;

typedef struct {
  uint8_t r, g, b;
} Error;

// All 12 KiB of PRUSS shared RAM: one byte per physical color channel.
static Error (*const errors)[CLOCKS][LANES] = (Error (*)[CLOCKS][LANES])0x10000;
typedef char CheckErrorSize[ROWS * sizeof(*errors) == 0x3000 ? 1 : -1];

static void seed(void) {
#ifdef SEED_ZERO
  memset(errors, 0, ROWS * sizeof(*errors));
#else
  unsigned row, x, lane;
  for (row = 0; row < ROWS; row++) {
    for (x = 0; x < CLOCKS; x++) {
      for (lane = 0; lane < LANES; lane++) {
        Error *e = &errors[row][x][lane];
        e->r = e->g = e->b = x * 149 + row * 16 + lane * 128;
      }
    }
  }
#ifdef SEED_SHUFFLE
  // Each 16x16 tile already contains all 256 phases. Shuffle whole RGB
  // triples in place, with a different, repeatable permutation per tile.
  {
    uint32_t state = 1;
    for (lane = 0; lane < LANES; lane++) {
      for (x = 0; x < CLOCKS; x += 16) {
        unsigned i;
        for (i = ROWS * 16 - 1; i > 0; i--) {
          unsigned j;
          Error tmp;
          state ^= state << 13;
          state ^= state >> 17;
          state ^= state << 5;
          j = state % (i + 1);
          tmp = errors[i / 16][x + i % 16][lane];
          errors[i / 16][x + i % 16][lane] = errors[j / 16][x + j % 16][lane];
          errors[j / 16][x + j % 16][lane] = tmp;
        }
      }
    }
  }
#endif
#endif
}

#ifdef MATCH_300
// At 300 Hz, deliver two 200 Hz scans' worth of light over three scans.
// Split 2*(value >> 4) + phase across the two input bytes. Encode each
// part 3*q+r as 4*q+r. Adding one makes the remainders carry at 3, so
// shifting their sum right by two gives the exact quotient by three.
static uint16_t upper[256];
static uint8_t lower[3][256];
static unsigned phase;

static void initThirds(void) {
  unsigned i, p;
  for (i = 0; i < 256; i++) {
    unsigned hi = 32 * i;
    upper[i] = hi + hi / 3;
    for (p = 0; p < 3; p++) {
      unsigned lo = 2 * (i >> 4) + p;
      lower[p][i] = lo + lo / 3 + 1;
    }
  }
  phase = 0;
}
#endif

static inline unsigned dither(uint16_t value, uint8_t *error) {
#ifdef MATCH_300
  unsigned target = ((unsigned)upper[value >> 8] + lower[phase][(uint8_t)value]) >> 2;
  unsigned sum = target + *error;
#else
  unsigned sum = (value >> 4) + *error;
#endif
  *error = (uint8_t)sum;
  return sum >> 8;
}

// The widest group of data pins spans six bits. Space the bits of each
// intensity six apart so one word holds that group for all five planes.
#define PLANE_STRIDE 6
#if PLANES * PLANE_STRIDE > 32
#error The packed GPIO groups must fit in one word
#endif
static uint32_t spread[1u << PLANES];

static void initSpread(void) {
  unsigned value, bit;
  for (value = 0; value < (1u << PLANES); value++) {
    uint32_t word = 0;
    for (bit = 0; bit < PLANES; bit++)
      word |= ((value >> bit) & 1u) << (bit * PLANE_STRIDE);
    spread[value] = word;
  }
}

static inline void pack(volatile OutputRow *out, unsigned x,
                        const unsigned *r, const unsigned *g, const unsigned *b) {
  // GPIO0[22:27], GPIO2[1:5] and GPIO2[22:24], in increasing pin order.
  uint32_t bank0 = spread[b[2]] | (spread[r[1]] << 1) |
                   (spread[b[1]] << 4) | (spread[r[2]] << 5);
  uint32_t low2 = spread[g[2]] | (spread[r[0]] << 1) | (spread[g[0]] << 2) |
                  (spread[g[1]] << 3) | (spread[b[0]] << 4);
  uint32_t high2 = spread[r[3]] | (spread[g[3]] << 1) | (spread[b[3]] << 2);
  unsigned bit;
  for (bit = 0; bit < PLANES; bit++) {
    out->plane[bit][x].bank0 = (bank0 & 0x33u) << 22;
    out->plane[bit][x].bank2 = ((low2 & 0x1fu) << 1) | ((high2 & 7u) << 22);
    bank0 >>= PLANE_STRIDE;
    low2 >>= PLANE_STRIDE;
    high2 >>= PLANE_STRIDE;
  }
}

static InputRow input;

#ifdef PROFILE
// Totals between acknowledgements, not just for the first scan of a
// frame. The two-second artwork watchdog keeps them within 32 bits.
static struct {
  uint32_t rows, prepare, copy, dither, receive;
} timing;
#endif

static void prepare(volatile OutputRow *out, const InputRow *src, unsigned row) {
  unsigned x, lane;
#ifdef PROFILE
  uint32_t start, ditherCycles = 0;
#endif
  memcpy(&input, src, sizeof(input));
#ifdef PROFILE
  timing.copy += PRU1_CTRL.CYCLE;
#endif
  for (x = 0; x < CLOCKS; x++) {
    unsigned r[LANES], g[LANES], b[LANES];
#ifdef PROFILE
    start = PRU1_CTRL.CYCLE;
#endif
    for (lane = 0; lane < LANES; lane++) {
      const RGB *p = &input.column[x].lane[lane];
      Error *e = &errors[row][x][lane];
      r[lane] = dither(p->r, &e->r);
      g[lane] = dither(p->g, &e->g);
      b[lane] = dither(p->b, &e->b);
    }
#ifdef MATCH_300
    // Stagger adjacent clocks, keeping RGB together. 16*64 clocks per
    // scan advances each pixel's phase by one modulo three.
    if (++phase == 3) phase = 0;
#endif
#ifdef PROFILE
    ditherCycles += PRU1_CTRL.CYCLE - start;
#endif
    pack(out, x, r, g, b);
  }
#ifdef PROFILE
  timing.dither += ditherCycles;
#endif
}

#endif
