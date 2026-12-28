package main

import (
	"fmt"
	"syscall"
)

// Launch Control XL, user template 1. The first two strips control the
// two voices; faders three and four control the whole composition.
func (s *spirals) control(cc, value byte) {
	v := &s.warm
	if cc%2 == 0 {
		v = &s.cool
	}
	unit := float64(value) / 127
	switch cc {
	case 13, 14:
		v.speed.Set((float64(value) - 64) / 160)
	case 29, 30:
		v.twist.Set((float64(value) - 64) / 24)
	case 49, 50:
		v.hue.Set(360 * unit)
	case 77, 78:
		v.warp.Set(0.35 * unit)
	case 79:
		s.mix.Set(unit)
	case 80:
		s.light.Set(unit * unit)
	}
}

// Read ALSA raw MIDI once per frame without blocking the display or
// requiring a native MIDI library in the cross-compiled ARM binary.
type midiInput struct {
	fd      int
	running bool
	haveCC  bool
	cc      byte
}

func openMIDI(path string) (*midiInput, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open MIDI input %s: %w", path, err)
	}
	return &midiInput{fd: fd}, nil
}

func (m *midiInput) poll(control func(byte, byte)) error {
	var buf [1024]byte
	n, err := syscall.Read(m.fd, buf[:])
	if err == syscall.EAGAIN || err == syscall.EINTR {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read MIDI input: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("MIDI input disconnected")
	}
	// Channel 1 CC pairs may share a status byte, span reads, or be
	// interrupted by real-time messages without losing running status.
	for _, b := range buf[:n] {
		switch {
		case b >= 0xf8:
			continue
		case b >= 0x80:
			m.running, m.haveCC = b == 0xb0, false
		case m.running && !m.haveCC:
			m.cc, m.haveCC = b, true
		case m.running:
			control(m.cc, b)
			m.haveCC = false
		}
	}
	return nil
}

func (m *midiInput) close() error { return syscall.Close(m.fd) }
