// Package launch talks to the original Launch Control XL via ALSA raw MIDI.
package launch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

type Port struct {
	fd          int
	feedback    bool
	status, key byte
	haveKey     bool
	last        Lights
}

func Open(path string, feedback bool) (*Port, error) {
	mode := syscall.O_RDONLY
	if feedback {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeCharDevice == 0 {
			return nil, fmt.Errorf("%s is not a MIDI device", path)
		}
		mode = syscall.O_RDWR
	}
	fd, err := syscall.Open(path, mode|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open MIDI %s: %w", path, err)
	}
	p := &Port{fd: fd, feedback: feedback}
	if feedback {
		// Select User 1 and reset its LED buffers.
		if err := p.send([]byte{0xf0, 0, 0x20, 0x29, 2, 0x11, 0x77, 0, 0xf7, 0xb0, 0, 0}); err != nil {
			return nil, errors.Join(err, syscall.Close(fd))
		}
	}
	return p, nil
}

func (p *Port) Close() error {
	var err error
	if p.feedback {
		err = p.send([]byte{0xb0, 0, 0})
	}
	return errors.Join(err, syscall.Close(p.fd))
}

func (p *Port) Poll(control func(byte, byte), note func(byte, bool)) error {
	var buf [1024]byte
	n, err := syscall.Read(p.fd, buf[:])
	if err == syscall.EAGAIN || err == syscall.EINTR {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read MIDI input: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("MIDI input disconnected")
	}
	// Channel 1 pairs can share running status, span reads and contain
	// real-time messages. Other channel and system messages cancel it.
	for _, b := range buf[:n] {
		switch {
		case b >= 0xf8:
			continue
		case b >= 0x80:
			p.status, p.haveKey = b, false
		case !p.haveKey:
			p.key, p.haveKey = b, true
		default:
			p.haveKey = false
			switch p.status {
			case 0xb0:
				control(p.key, b)
			case 0x80, 0x90:
				if note != nil {
					note(p.key, p.status == 0x90 && b != 0)
				}
			}
		}
	}
	return nil
}

// Indexed by the XL's SysEx LED numbers: 24 knobs, two rows of eight
// pads and the four side buttons. The faders have no LEDs.
type Lights [44]byte

const (
	Off   = 0x0c
	Red   = 0x0f
	Amber = 0x3f
	Green = 0x3c
	Dim   = 0x1c
)

func (p *Port) Show(l Lights) error {
	if l == p.last {
		return nil
	}
	msg := []byte{0xf0, 0, 0x20, 0x29, 2, 0x11, 0x78, 0}
	for i, color := range l {
		msg = append(msg, byte(i), color)
	}
	if err := p.send(append(msg, 0xf7)); err != nil {
		return err
	}
	p.last = l
	return nil
}

func (p *Port) send(msg []byte) error {
	n, err := syscall.Write(p.fd, msg)
	if err != nil {
		return fmt.Errorf("write Launch Control XL: %w", err)
	}
	if n != len(msg) {
		return fmt.Errorf("write Launch Control XL: %w", io.ErrShortWrite)
	}
	return nil
}
