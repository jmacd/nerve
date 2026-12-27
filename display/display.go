// Package display sends linear RGB16 artwork to the two-panel Nerve firmware.
package display

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

const Size = 64

type RGB struct{ R, G, B uint16 }

// Frame is addressed as frame[y][x]. Full scale is the lab's 16 us exposure.
type Frame [Size][Size]RGB

// Stats are cumulative since PRU startup. One PRU cycle is 5 ns.
type Stats struct {
	Refreshes, LateRows, MaxRowCycles, MaxPrepCycles uint32
}

type Display struct {
	device *os.File
	packet uint32
}

func Open() (*Display, error) {
	f, err := os.OpenFile("/dev/rpmsg_pru31", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return &Display{device: f}, nil
}

func (d *Display) Close() error { return d.device.Close() }

// Present waits until PRU0 has scanned the last row of this frame. Only
// one writer may use the device. Restart the firmware after a failed upload.
func (d *Display) Present(frame *Frame) (Stats, error) {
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
					binary.LittleEndian.PutUint16(msg[i:], p.R)
					binary.LittleEndian.PutUint16(msg[i+2:], p.G)
					binary.LittleEndian.PutUint16(msg[i+4:], p.B)
					i += 6
				}
			}
			n, err := d.device.Write(msg[:])
			if err != nil {
				return Stats{}, fmt.Errorf("packet %d: %w", d.packet, err)
			}
			if n != len(msg) {
				return Stats{}, io.ErrShortWrite
			}
			d.packet++
		}
	}

	// RPMsg reads are datagrams; the TI driver returns an entire message.
	var buf [496]byte
	n, err := d.device.Read(buf[:])
	if err != nil {
		return Stats{}, fmt.Errorf("frame acknowledgement: %w", err)
	}
	if n != 24 {
		return Stats{}, fmt.Errorf("expected 24-byte acknowledgement, got %d", n)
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
	return Stats{
		Refreshes:     word(buf[4:]),
		LateRows:      word(buf[8:]),
		MaxRowCycles:  word(buf[12:]),
		MaxPrepCycles: word(buf[16:]),
	}, nil
}
