// PRU1 prepares each refresh from the last complete DDR bank.
#include "rows.h"
#include "mailbox.h"
#include "timer.h"

int main(void) {
  const Frame *banks = (const Frame *)box.ddr;
  uint32_t active = 0, next = 0, total = 0, longest = 0;
  initSpread();
  seed();

  for (;;) {
    unsigned row = next % ROWS;
    volatile OutputRow *out = &pipe->slot[next & 1];
    uint32_t elapsed;
    if (pipe->fault) {
      box.fault = pipe->fault;
      __halt();
    }
    if (active != box.checked && pipe->shown == active) {
      box.refreshes = pipe->consumed / ROWS;
      box.late = pipe->late;
      box.maxRow = pipe->maxRow;
      box.maxPrep = longest;
      box.prepared = next;
      box.prepCycles = total;
      box.checked = active;
    }
    if (next - pipe->consumed == 2) {
      __delay_cycles(100);
      continue;
    }
    if (!row) active = box.published;
    if (!active) continue;
    restartTimer(TIMER1);
    prepare(out, &banks[active & 1].row[row], row);
    elapsed = TIMER1->cycle;
    total += elapsed;
    if (elapsed > longest) longest = elapsed;
    out->frame = active;
    pipe->produced = ++next;
  }
}
