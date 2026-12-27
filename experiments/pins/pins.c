// Octoscroller v1: identify the latch without assuming which pin blanks the panel.
#include <stdint.h>
#include <am335x/pru_cfg.h>
#include <am335x/pru_ctrl.h>

static volatile uint32_t *const gpio0 = (volatile uint32_t *)0x44e07000;
static volatile uint32_t *const gpio1 = (volatile uint32_t *)0x4804c000;
static volatile uint32_t *const gpio2 = (volatile uint32_t *)0x481ac000;
static volatile uint32_t *const gpio3 = (volatile uint32_t *)0x481ae000;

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

// The checkerboard's nested pulses strobe both candidates.
static void strobe(void) {
  gpio1[SET] = P9_12;
  __delay_cycles(20);
  pulse(P8_26);
  gpio1[CLEAR] = P9_12;
  __delay_cycles(20);
}

// Each socket gets its first N bars. Drive both red lanes together.
static void bar(unsigned number, unsigned width) {
  if (number <= 1) {
    gpio2[SET] = BIT(2);
    gpio0[SET] = BIT(23);
  }
  if (number <= 2) {
    gpio0[SET] = BIT(27);
    gpio2[SET] = BIT(22);
  }
  if (number <= 3) {
    gpio0[SET] = BIT(30);
    gpio1[SET] = BIT(16);
  }
  if (number <= 4) {
    gpio0[SET] = BIT(2);
    gpio3[SET] = BIT(21);
  }
  if (number <= 5) {
    gpio2[SET] = BIT(25);
    gpio0[SET] = BIT(9);
  }
  if (number <= 6) gpio2[SET] = BIT(16) | BIT(13);
  if (number <= 7) gpio2[SET] = BIT(11) | BIT(6);
  gpio3[SET] = BIT(17) | BIT(14);
  __delay_cycles(40);
  clocks(width);
  gpio0[CLEAR] = BIT(23) | BIT(27) | BIT(30) | BIT(2) | BIT(9);
  gpio1[CLEAR] = BIT(16);
  gpio2[CLEAR] = BIT(2) | BIT(22) | BIT(25) | BIT(16) | BIT(13) | BIT(11) | BIT(6);
  gpio3[CLEAR] = BIT(21) | BIT(17) | BIT(14);
  __delay_cycles(40);
}

static void clear_row(void) {
  clocks(64);
  strobe();
}

static void sockets(void) {
  unsigned i;
  for (i = 1; i <= 8; i++) {
    bar(i, 4);
    clocks(4);
  }
  strobe();
  clear_row();
  __delay_cycles(16000);
}

// Hold one candidate high while the shift register is stable. OE high
// blanks the panel; LAT high can only re-latch the same pixels. Both
// patterns get some exposure during the shift that clears the row.
static void hold(uint32_t pin) {
  strobe();
  gpio1[SET] = pin;
  __delay_cycles(20000);
  gpio1[CLEAR] = pin;
  __delay_cycles(40);
  clear_row();
}

static void compare(void) {
  clocks(28);
  bar(1, 8);
  clocks(28);
  hold(P9_12);

  clocks(14);
  bar(1, 4);
  clocks(28);
  bar(1, 4);
  clocks(14);
  hold(P8_26);
}

static void scan(unsigned identify) {
  unsigned row;
  for (row = 0; row < 16; row++) {
    gpio1[CLEAR] = ROWS;
    gpio1[SET] = row << 12;
    __delay_cycles(40);

    if (identify) {
      sockets();
    } else {
      compare();
    }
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
    uint32_t now = PRU0_CTRL.CYCLE;
    if (now < 1000000000u) {
      scan(1);
    } else if (now < 1200000000u) {
      __delay_cycles(200000);
    } else {
      scan(0);
    }
  }
  gpio1[SET] = BOTH;
  __halt();
}
