package data

const WelcomeText = `WIP

Has bugs.
......
1. Welcome
2. Fractal
3. Two colors
4. C99
5. Gradients
6. Circle
7. Open Mic
`

const LastPage = `
Lightstep is the job I love
where donuts rain down from above
I trace all day and I slack all night ...
still, something doesn't feel quite right.
What I crave is a little break,
where I eat great snacks and make mistakes.
Come from near and come from far,
all of us can be a star
being different is ho we are
and that's why we love Salad Bar.
`

const Manifesto = `
void main(void) {
  reset_hardware_state();

  wait_for_virtio_ready();

  control_t *ctrl = setup_controls();

  setup_transport();

  setup_dma_channel_zero();

  init_test_buffer();

  frame_banks[0] = (dbl_pixel_t *)(resourceTable.framebufs.pa);
  frame_banks[1] = (dbl_pixel_t *)(resourceTable.framebufs.pa + FRAMEBUF_BANK_SIZE);

  local_banks[0] = (dbl_pixel_t *)0x10000;
  local_banks[1] = (dbl_pixel_t *)0x11000;

  uint32_t unused;

  // Fill the first bank.
  start_dma(0, 1, FRAMEBUF_FRAMES_PER_BANK - 1, FRAMEBUF_PARTS_PER_FRAME - 1);
  wait_dma(&unused);

  // For two banks
  uint32_t localIndex = 0;
  uint32_t currentBank = 0;
  while (1) {
    // For 256 frames per bank
    uint32_t frame;
    uint32_t restart_signaled = 0;

    for (frame = 0; frame < FRAMEBUF_FRAMES_PER_BANK; frame++) {
      uint32_t row = 0;
      uint32_t part;

      // For 4 parts per frame
      for (part = 0; part < FRAMEBUF_PARTS_PER_FRAME; part++) {

        dbl_pixel_t *pixptr = local_banks[localIndex];

        localIndex ^= 1;

        // Start a DMA to fill the next local bank.
        currentBank = start_dma(localIndex, currentBank, frame, part);

        // For 4 scans per part
        uint32_t scan;
        for (scan = 0; scan < FRAMEBUF_SCANS_PER_PART; scan++, row++) {

          uint32_t pix;
          // For 64 pixels width
          for (pix = 0; pix < 64; pix++) {

            // Set 2 pixels
            setPix(pixptr++);
            toggleClock();
          }

          latchRows(row);

          // Slow down to see what's happening.
          // __delay_cycles(10000000);
        }
        wait_dma(&restart_signaled);
      }

      ctrl->framecount++;
    }

    if (restart_signaled != 0) {
      send_to_arm();
    }
  }
}
`

const Technical = `THIS device is a Beaglebone Black single board
computer, an based on the Texas Instruments am3358 system on a chip.
Among other things, it has two 200MhZ real-time microcontrollers
called PRUs ("Programmable Realtime Units") which run alongside the
Linux/ARM based system.

Like all good embedded environments, the Hello World of PRU
programming is to flash an LED panel.  Some call this bit banging, I
don't mind.

The HUB75 LED panels have 6 data pins each (2 Red, 2 Green, 2 Blue),
conveying two pixels per clock.  They are 32-lane, 64-long shift
registers.  There are two active scan-lines, meaning 1/16 of the panel
is lighted at any moment.  The PRU "clocks out" 16 pixels in parallel,
2 per panel, by modulating 4 address lines, and CLOCK, LATCH, and
ENABLE signals.  The software is actually rendering 8 panels, but I
can only get two working (because electricity).

The board is configured with the necessary 48+4+3=55 GPIO pins.  The chip
features 4 32-bit GPIO banks, but not all of the pins are available,
so it requires writing all 4 GPIO banks to cover the 55 pins.

Then: 16 8-bit bytes define 16 3-bit pixels.  It takes 64 of these to
complete a pair of scan-lines (1024 bytes).  It takes 16 of those to
complete a frame (16KiB).  The ARM processor constructs a frame buffer
sequence of 64 frames (1MiB) encoding 6-bits of color.

Here, a single PRU has allcoated 12KiB of fast local data memory and
configured Direct Memory Access controller to copy the frame buffer
through local memory 4KiB at a time, again double-buffering.

It's glitchy, but when you're entertaining 8 year olds that's a
feature.  The DMA program could be better.  This is a lot of fun.
`
