// PRU1 receives artwork, accumulates fractional light and prepares the
// GPIO words for PRU0. It never touches the GPIO registers.
#include "pipeline.h"
#include "resources.h"
#include <am335x/pru_cfg.h>
#include <am335x/pru_ctrl.h>
#include <am335x/pru_intc.h>
#include <pru_rpmsg.h>
#include "rows.h"

volatile register uint32_t __R31;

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
