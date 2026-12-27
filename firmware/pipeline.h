#ifndef NERVE_PIPELINE_H
#define NERVE_PIPELINE_H

#include <stdint.h>

#define ROWS 16
#define CLOCKS 64
#define PLANES 5
#define LANES 4
#define BIT(n) (1u << (n))

// One column clock shifts four RGB pixels: J1 upper/lower, J2 upper/lower.
typedef struct {
  uint16_t r, g, b;
} RGB;

typedef struct {
  RGB lane[LANES];
} Column;

typedef struct {
  Column column[CLOCKS];
} InputRow;

typedef struct {
  InputRow row[ROWS];
} Frame;

typedef struct {
  uint32_t bank0, bank2;
} Pixel;

typedef struct {
  Pixel plane[PLANES][CLOCKS];
  uint32_t frame;
} OutputRow;

// PRU0 owns consumed and all scan statistics. PRU1 publishes produced
// only after the entire row is in SRAM. The counters count rows, not frames.
typedef struct {
  uint32_t produced;
  uint32_t consumed;
  uint32_t shown;
  uint32_t late;
  uint32_t maxRow;
  uint32_t fault;
  OutputRow slot[2];
} Pipeline;

// 200 MHz / (16 row addresses * 200 refreshes per second).
#define ROW_CYCLES 62500u

#endif
