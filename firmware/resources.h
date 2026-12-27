// PRU1: a double framebuffer in DDR and one RPMsg device. The TI support
// package supplies the PRU1 interrupt map for incoming event 19.
#include <stddef.h>
#include <rsc_types.h>
#include <pru_virtio_ids.h>
#include "intc_map_1.h"

struct Resources {
  struct resource_table base;
  uint32_t offset[2];
  struct fw_rsc_carveout frames;
  struct fw_rsc_vdev rpmsg;
  struct fw_rsc_vdev_vring tx, rx;
};

#pragma DATA_SECTION(resources, ".resource_table")
#pragma RETAIN(resources)
struct Resources resources = {
  {1, 2, 0, 0},
  {offsetof(struct Resources, frames), offsetof(struct Resources, rpmsg)},
  {TYPE_CARVEOUT, FW_RSC_ADDR_ANY, 0, 2 * sizeof(Frame), 0, 0, "frames"},
  {TYPE_VDEV, VIRTIO_ID_RPMSG, 0, 1, 0, 0, 0, 2, {0, 0}},
  {FW_RSC_ADDR_ANY, 16, 16, 0, 0},
  {FW_RSC_ADDR_ANY, 16, 16, 0, 0},
};
