// PRU1 receives artwork, accumulates fractional light and prepares the
// GPIO words for PRU0. It never touches the GPIO registers.
#include "pipeline.h"
#include "resources.h"
#include <am335x/pru_cfg.h>
#include <am335x/pru_ctrl.h>
#include <am335x/pru_intc.h>
#include <pru_rpmsg.h>
#include <string.h>

volatile register uint32_t __R31;

static volatile Pipeline *const pipe = (volatile Pipeline *)0x2800;

typedef struct {
  uint8_t r, g, b;
} Error;

// All 12 KiB of PRUSS shared RAM: one byte per physical color channel.
static Error (*const errors)[CLOCKS][LANES] = (Error (*)[CLOCKS][LANES])0x10000;
typedef char CheckErrorSize[ROWS * sizeof(*errors) == 0x3000 ? 1 : -1];

#define TO_ARM 18
#define FROM_ARM 19
#define PORT 31
#define CHUNK 16
#define PACKETS (ROWS * CLOCKS / CHUNK)

static struct pru_rpmsg_transport transport;
static union {
  uint8_t bytes[RPMSG_MESSAGE_SIZE];
  struct {
    uint32_t sequence;
    Column column[CHUNK];
  } packet;
} payload;

static void connect(void) {
  char name[RPMSG_NAME_SIZE] = "rpmsg-pru";
  volatile uint8_t *status = &resources.rpmsg.status;
  int16_t result;
  CT_INTC.SICR_bit.STS_CLR_IDX = FROM_ARM;
  while (!(*status & 4)) {} // VIRTIO_CONFIG_S_DRIVER_OK
  if (pru_rpmsg_init(&transport, &resources.tx, &resources.rx, TO_ARM, FROM_ARM)
      != PRU_RPMSG_SUCCESS) __halt();
  do {
    result = pru_rpmsg_channel(RPMSG_NS_CREATE, &transport, name, PORT);
  } while (result == PRU_RPMSG_NO_BUF_AVAILABLE);
  if (result != PRU_RPMSG_SUCCESS) __halt();
}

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

static void reply(uint16_t peer, uint32_t frame, uint32_t maxPrep, uint32_t fault) {
#ifdef PROFILE
  uint32_t stats[11];
  stats[6] = timing.rows;
  stats[7] = timing.prepare;
  stats[8] = timing.copy;
  stats[9] = timing.dither;
  stats[10] = timing.receive;
  memset(&timing, 0, sizeof(timing));
#else
  uint32_t stats[6];
#endif
  stats[0] = frame;
  stats[1] = pipe->consumed / ROWS;
  stats[2] = pipe->late;
  stats[3] = pipe->maxRow;
  stats[4] = maxPrep;
  stats[5] = fault;
  if (pru_rpmsg_send(&transport, PORT, peer, stats, sizeof(stats)) != PRU_RPMSG_SUCCESS)
    __halt();
}

int main(void) {
  Frame *banks = (Frame *)resources.frames.pa;
  uint32_t packet = 0, active = 0, next = 0, maxPrep = 0;
  unsigned pending = 0, awaiting = 0;
  uint16_t peer = 0, dst, len;
  CT_CFG.SYSCFG_bit.STANDBY_INIT = 0;
#ifdef PROFILE
  memset(&timing, 0, sizeof(timing));
#endif
  initSpread();
#ifdef MATCH_300
  initThirds();
#endif
  seed();
  connect();
  if (!banks) __halt();

  for (;;) {
    if (pipe->fault) {
      if (peer) reply(peer, active, maxPrep, pipe->fault);
      __halt();
    }
    if (awaiting && pipe->shown == packet / PACKETS) {
      reply(peer, active, maxPrep, 0);
      awaiting = 0;
    }
    if (__R31 & BIT(31)) {
      CT_INTC.SICR_bit.STS_CLR_IDX = FROM_ARM;
      pending = 1;
    }
    // Consume at most one fragment between rows, draining coalesced kicks
    // while the two output slots are full.
    if (pending && !awaiting) {
#ifdef PROFILE
      uint32_t start = PRU1_CTRL.CYCLE;
#endif
      int16_t result = pru_rpmsg_receive(&transport, &peer, &dst, payload.bytes, &len);
      if (result == PRU_RPMSG_NO_BUF_AVAILABLE) {
        pending = 0;
      } else if (result != PRU_RPMSG_SUCCESS) {
        __halt();
      } else {
        unsigned offset = packet % PACKETS;
        if (len != sizeof(payload.packet) || payload.packet.sequence != packet) {
          reply(peer, active, maxPrep, 4);
          __halt();
        }
        memcpy((uint8_t *)&banks[(active + 1) & 1] + offset * sizeof(payload.packet.column),
               payload.packet.column, sizeof(payload.packet.column));
#ifdef PROFILE
        timing.receive += PRU1_CTRL.CYCLE - start;
#endif
        packet++;
        if (packet % PACKETS == 0) awaiting = 1;
      }
    }
    if (next - pipe->consumed == 2) {
      __delay_cycles(100);
      continue;
    }
    if (next % ROWS == 0 && awaiting) active = packet / PACKETS;
    if (active) {
      unsigned row = next % ROWS;
      volatile OutputRow *out = &pipe->slot[next & 1];
      uint32_t cycles;
      PRU1_CTRL.CTRL_bit.CTR_EN = 0;
      PRU1_CTRL.CYCLE = 0;
      PRU1_CTRL.CTRL_bit.CTR_EN = 1;
      prepare(out, &banks[active & 1].row[row], row);
      cycles = PRU1_CTRL.CYCLE;
#ifdef PROFILE
      timing.rows++;
      timing.prepare += cycles;
#endif
      if (cycles > maxPrep) maxPrep = cycles;
      out->frame = active;
      pipe->produced = ++next;
    }
  }
}
