// Octoscroller v1: identify the latch without assuming which pin blanks the panel.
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
#define P9_12 BIT(28)
#define P8_26 BIT(29)
#define BOTH (P9_12 | P8_26)

static void pulse(uint32_t bits) {
  gpio1[SET] = bits;
  __delay_cycles(20);
  gpio1[CLEAR] = bits;
  __delay_cycles(20);
}

static void clocks(unsigned count) {
  while (count--) {
    pulse(CLOCK);
  }
}

static void bar(unsigned width) {
  // J1 red and J3 green, both upper and lower halves.
  gpio2[SET] = BIT(2);
  gpio1[SET] = BIT(18);
  gpio0[SET] = BIT(23) | BIT(3);
  __delay_cycles(40);
  clocks(width);
  gpio2[CLEAR] = BIT(2);
  gpio1[CLEAR] = BIT(18);
  gpio0[CLEAR] = BIT(23) | BIT(3);
  __delay_cycles(40);
}

static void clear_row(void) {
  clocks(64);
  pulse(BOTH);
}

static void scan(void) {
  unsigned row;
  for (row = 0; row < 16; row++) {
    gpio1[CLEAR] = ROWS;
    gpio1[SET] = row << 12;
    __delay_cycles(40);

    // Start with black latched. Only a pulse on LAT can make a pattern
    // visible; a pulse on OE just blanks black. Shift in zeros during the
    // exposure, then strobe both candidates to latch black again.
    clocks(28);
    bar(8);
    clocks(28);
    pulse(P9_12);
    clear_row();

    clocks(14);
    bar(4);
    clocks(28);
    bar(4);
    clocks(14);
    pulse(P8_26);
    clear_row();

    __delay_cycles(16000);
  }
}

int main(void) {
  unsigned frame;
  CT_CFG.SYSCFG_bit.STANDBY_INIT = 0;
  gpio1[CLEAR] = CLOCK | BOTH;
  clear_row();

  PRU0_CTRL.CTRL_bit.CTR_EN = 0;
  PRU0_CTRL.CYCLE = 0;
  PRU0_CTRL.CTRL_bit.CTR_EN = 1;
  // End in darkness even if the SSH session disappears. The frame limit
  // is a backstop if the 200 MHz counter isn't advancing.
  for (frame = 0; frame < 6000 && PRU0_CTRL.CYCLE < 2400000000u; frame++) {
    scan();
  }
  gpio1[SET] = BOTH;
  __halt();
}
