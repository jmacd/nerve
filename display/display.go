// Package display sends linear RGB16 artwork to the two-panel Nerve firmware.
package display

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/jmacd/nerve/internal/uio"
)

const Size = 64

type RGB struct{ R, G, B uint16 }

// Frame is addressed as frame[y][x]. At 200 Hz, full scale is just under
// 16 us of exposure per refresh.
type Frame [Size][Size]RGB

type Stats struct {
	// Cumulative since PRU startup. One PRU cycle is 5 ns.
	Refreshes, LateRows, MaxRowCycles, MaxPrepCycles uint32

	// For this presentation only, when profiling.
	Timing Timing
}

// Timing covers one upload on the host and all PRU1 work between replies.
// A single artwork frame can span many preparations of the same rows.
type Timing struct {
	Pack, Write, Ack time.Duration

	// UIO reports total preparation time, without the RPMsg stage breakdown.
	UIO                                                       bool
	Rows, PrepCycles, CopyCycles, DitherCycles, ReceiveCycles uint32
}

type Display struct {
	device     *os.File
	uio        *uioDisplay
	packet     uint32
	pending    bool
	timing     Timing
	correction *correction

	// Profile enables timing. RPMsg requires a profiling build of PRU1.
	Profile bool
}

// Open uses RPMsg unless the UIO launcher passed an open PRUSS descriptor.
func Open() (*Display, error) {
	if value, ok := os.LookupEnv("NERVE_UIO_FD"); ok {
		fd, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("NERVE_UIO_FD: %w", err)
		}
		link, err := uio.Open(fd)
		if err != nil {
			return nil, err
		}
		return &Display{uio: &uioDisplay{link: link}}, nil
	}
	f, err := os.OpenFile("/dev/rpmsg_pru31", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return &Display{device: f}, nil
}

func (d *Display) Close() error {
	var err error
	if d.pending {
		_, err = d.Wait()
	}
	if d.uio != nil {
		return errors.Join(err, d.uio.link.Close())
	}
	return errors.Join(err, d.device.Close())
}

// Present waits until PRU0 has scanned the last row of this frame. Only
// one writer may use the device. Restart the firmware after a failed upload.
func (d *Display) Present(frame *Frame) (Stats, error) {
	if err := d.Upload(frame); err != nil {
		return Stats{}, err
	}
	return d.Wait()
}

// Upload transfers the whole frame before returning, so the caller can immediately
// reuse frame. Call Wait before the next upload. Use only one writer.
func (d *Display) Upload(frame *Frame) error {
	if d.pending {
		return errors.New("previous frame still awaiting acknowledgement")
	}
	if d.uio != nil {
		return d.uploadUIO(frame)
	}
	var timing Timing
	var uploadStart, writeStart time.Time
	if d.Profile {
		uploadStart = time.Now()
	}
	// Four lanes per clock, 16 clocks per packet, four packets per row
	// address. Transpose the original J1 upper/lower, J2 upper/lower
	// scan order for the two vertically mounted panels.
	const clocks = 16
	var msg [4 + clocks*4*6]byte
	for row := 0; row < 16; row++ {
		for start := 0; start < Size; start += clocks {
			binary.LittleEndian.PutUint32(msg[:], d.packet)
			i := 4
			for y := start; y < start+clocks; y++ {
				for _, x := range [...]int{row, row + 16, row + 32, row + 48} {
					p := frame[y][x]
					if d.correction != nil {
						p = d.correction.pixel(x, p)
					}
					binary.LittleEndian.PutUint16(msg[i:], p.R)
					binary.LittleEndian.PutUint16(msg[i+2:], p.G)
					binary.LittleEndian.PutUint16(msg[i+4:], p.B)
					i += 6
				}
			}
			if d.Profile {
				writeStart = time.Now()
			}
			n, err := d.device.Write(msg[:])
			if d.Profile {
				timing.Write += time.Since(writeStart)
			}
			if err != nil {
				return fmt.Errorf("packet %d: %w", d.packet, err)
			}
			if n != len(msg) {
				return io.ErrShortWrite
			}
			d.packet++
		}
	}
	if d.Profile {
		timing.Pack = time.Since(uploadStart) - timing.Write
	}
	d.timing = timing
	d.pending = true
	return nil
}

// Wait verifies that PRU0 has displayed the outstanding frame. Timing.Ack
// measures only time spent reading the reply, excluding overlapping work.
func (d *Display) Wait() (Stats, error) {
	if !d.pending {
		return Stats{}, fmt.Errorf("no frame awaiting acknowledgement")
	}
	d.pending = false
	if d.uio != nil {
		return d.waitUIO()
	}
	timing := d.timing
	// RPMsg reads are datagrams; the TI driver returns an entire message.
	var buf [496]byte
	var ackStart time.Time
	want := 24
	if d.Profile {
		ackStart = time.Now()
		want = 44
	}
	n, err := d.device.Read(buf[:])
	if d.Profile {
		timing.Ack = time.Since(ackStart)
	}
	if err != nil {
		return Stats{}, fmt.Errorf("frame acknowledgement: %w", err)
	}
	if n != want {
		return Stats{}, fmt.Errorf("expected %d-byte acknowledgement, got %d (check PRU1 profile setting)", want, n)
	}
	word := binary.LittleEndian.Uint32
	if fault := word(buf[20:]); fault != 0 {
		reasons := [...]string{"", "row timeout", "mixed frame", "artwork timeout", "invalid packet"}
		if fault < uint32(len(reasons)) {
			return Stats{}, fmt.Errorf("PRU fault: %s", reasons[fault])
		}
		return Stats{}, fmt.Errorf("unknown PRU fault %d", fault)
	}
	if got, want := word(buf[:]), d.packet/64; got != want {
		return Stats{}, fmt.Errorf("PRU acknowledged frame %d, expected %d", got, want)
	}
	if d.Profile {
		timing.Rows = word(buf[24:])
		timing.PrepCycles = word(buf[28:])
		timing.CopyCycles = word(buf[32:])
		timing.DitherCycles = word(buf[36:])
		timing.ReceiveCycles = word(buf[40:])
		if timing.Rows == 0 || uint64(timing.CopyCycles)+uint64(timing.DitherCycles) > uint64(timing.PrepCycles) {
			return Stats{}, fmt.Errorf("inconsistent PRU1 timing: %+v", timing)
		}
	}
	return Stats{
		Refreshes:     word(buf[4:]),
		LateRows:      word(buf[8:]),
		MaxRowCycles:  word(buf[12:]),
		MaxPrepCycles: word(buf[16:]),
		Timing:        timing,
	}, nil
}
