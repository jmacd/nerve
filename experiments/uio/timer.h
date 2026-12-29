// The AM335x PRU counters stop at 0xffffffff (about 21 seconds).
#include <stdint.h>

typedef struct {
  uint32_t control, status, wake, cycle;
} Timer;

#define TIMER0 ((volatile Timer *)0x22000)
#define TIMER1 ((volatile Timer *)0x24000)

static inline void restartTimer(volatile Timer *timer) {
  timer->control &= ~(1u << 3);
  timer->cycle = 0;
  timer->control |= 1u << 3;
}
