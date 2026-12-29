// Package uio exchanges two-panel frame banks with the running PRU1 firmware.
// The launcher holds the UIO lock and owns both cores and the GPIO requests.
package uio

import (
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Bank matches Frame in firmware/pipeline.h, in row, clock, lane order.
type Bank [16][64][4]struct{ R, G, B uint16 }

// Match experiments/uio/mailbox.h. PRU1 publishes Checked last and leaves
// the report untouched until the host publishes the next bank.
type mailbox struct {
	ddr, published, checked uint32
	Report
	fault uint32
}

type Report struct {
	BadPixel, CopyCycles             uint32
	Refreshes, Late, MaxRow, MaxPrep uint32
	Prepared, PrepCycles             uint32
}

type Link struct {
	file       *os.File
	local, ddr []byte
	box        *mailbox
	banks      *[2]Bank
	sequence   uint32
}

func Open(fd int) (*Link, error) {
	if fd < 3 {
		return nil, fmt.Errorf("invalid UIO descriptor %d", fd)
	}
	const path = "/dev/uio/pruss/module"
	f := os.NewFile(uintptr(fd), path)
	if f == nil {
		return nil, fmt.Errorf("invalid UIO descriptor %d", fd)
	}
	l := &Link{file: f}
	if err := l.mapDevice(path); err != nil {
		return nil, errors.Join(err, l.Close())
	}
	return l, nil
}

func (l *Link) mapDevice(path string) error {
	want, err := os.Stat(path)
	if err != nil {
		return err
	}
	got, err := l.file.Stat()
	if err != nil {
		return err
	}
	if got.Mode()&os.ModeCharDevice == 0 || !os.SameFile(got, want) {
		return fmt.Errorf("expected a descriptor for %s", path)
	}
	fd := int(l.file.Fd())
	const rw = syscall.PROT_READ | syscall.PROT_WRITE
	l.local, err = syscall.Mmap(fd, 0, 0x4000, rw, syscall.MAP_SHARED)
	if err != nil {
		return fmt.Errorf("map PRUSS: %w", err)
	}
	// UIO selects the DDR map by page index, not physical address.
	l.ddr, err = syscall.Mmap(fd, int64(os.Getpagesize()), 2*int(unsafe.Sizeof(Bank{})), rw, syscall.MAP_SHARED)
	if err != nil {
		return fmt.Errorf("map DDR: %w", err)
	}
	l.box = (*mailbox)(unsafe.Pointer(&l.local[0x3f00]))
	l.banks = (*[2]Bank)(unsafe.Pointer(&l.ddr[0]))
	if l.box.ddr == 0 || l.box.published != 0 || l.box.checked != 0 {
		return errors.New("expected a freshly initialized PRU1 mailbox")
	}
	return nil
}

func (l *Link) Close() error {
	var err error
	if l.ddr != nil {
		err = syscall.Munmap(l.ddr)
	}
	if l.local != nil {
		err = errors.Join(err, syscall.Munmap(l.local))
	}
	return errors.Join(err, l.file.Close())
}

type Fault uint32

func (f Fault) Error() string {
	reasons := [...]string{"", "row timeout", "mixed frame", "artwork timeout", "invalid packet",
		"GPIO1 control readback", "GPIO0 data readback", "GPIO2 data readback"}
	if f > 0 && f < Fault(len(reasons)) {
		return "PRU fault: " + reasons[f]
	}
	return fmt.Sprintf("PRU fault %#x", uint32(f))
}

func (l *Link) Publish(src *Bank) error {
	if fault := atomic.LoadUint32(&l.box.fault); fault != 0 {
		return Fault(fault)
	}
	if atomic.LoadUint32(&l.box.checked) != l.sequence {
		return fmt.Errorf("frame %d still awaiting acknowledgement", l.sequence)
	}
	if l.sequence == ^uint32(0) {
		return errors.New("UIO frame sequence exhausted; restart the player")
	}
	l.sequence++
	// Array assignment emits individual 16-bit stores on ARMv7.
	copy(l.banks[l.sequence&1][:], src[:])
	atomic.StoreUint32(&l.box.published, l.sequence)
	return nil
}

func (l *Link) Wait() (Report, error) {
	start := time.Now()
	for {
		if fault := atomic.LoadUint32(&l.box.fault); fault != 0 {
			return Report{}, Fault(fault)
		}
		ack := atomic.LoadUint32(&l.box.checked)
		if ack == l.sequence {
			return l.box.Report, nil
		}
		if ack != l.sequence-1 {
			return Report{}, fmt.Errorf("unexpected acknowledgement %d for frame %d", ack, l.sequence)
		}
		if time.Since(start) > 250*time.Millisecond {
			return Report{}, fmt.Errorf("frame %d timed out, last acknowledgement %d", l.sequence, ack)
		}
	}
}
