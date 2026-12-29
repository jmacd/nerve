// Send two-panel RGB16 frames to the GPIO-free PRU1 verifier.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/jmacd/nerve/display"
)

// Match Frame in firmware/pipeline.h and the mailbox in verify.c.
type bank [16][display.Size][4]display.RGB
type mailbox struct {
	ddr, published, checked, badPixel, copyCycles uint32
}

type probe struct {
	box      *mailbox
	banks    *[2]bank
	sequence uint32
}

func pattern(frame *display.Frame, sequence uint32) {
	for y := range frame {
		for x := range frame[y] {
			r := uint16(sequence*7919) + uint16(y*display.Size+x)
			frame[y][x] = display.RGB{R: r, G: ^r, B: r ^ 0xa55a}
		}
	}
}

func pack(dst *bank, frame *display.Frame) {
	for row := range dst {
		for y := range dst[row] {
			for lane := range dst[row][y] {
				dst[row][y][lane] = frame[y][row+16*lane]
			}
		}
	}
}

type timing struct {
	pack, publish, throughAck, rowCopy time.Duration
}

func (p *probe) send(corrupt bool) (timing, error) {
	p.sequence++
	var frame display.Frame
	var packed bank
	pattern(&frame, p.sequence)
	if corrupt {
		frame[63][63].B ^= 1
	}
	start := time.Now()
	pack(&packed, &frame)
	ready := time.Now()
	// Array assignment emits individual 16-bit stores on ARMv7.
	copy(p.banks[p.sequence&1][:], packed[:])
	// Publish only after the whole bank is visible. One frame in flight.
	atomic.StoreUint32(&p.box.published, p.sequence)
	sent := time.Now()
	for atomic.LoadUint32(&p.box.checked) != p.sequence {
		if time.Since(sent) > 250*time.Millisecond {
			return timing{}, fmt.Errorf("frame %d timed out, last checked %d", p.sequence, atomic.LoadUint32(&p.box.checked))
		}
	}
	done := time.Now()
	bad := atomic.LoadUint32(&p.box.badPixel)
	if corrupt {
		if bad != 4096 {
			return timing{}, fmt.Errorf("expected injected error at pixel 4096, got %d", bad)
		}
		return timing{}, nil
	}
	if bad != 0 {
		return timing{}, fmt.Errorf("frame %d: mismatch at pixel %d", p.sequence, bad)
	}
	cycles := atomic.LoadUint32(&p.box.copyCycles)
	if cycles == 0 {
		return timing{}, fmt.Errorf("frame %d: PRU1 cycle counter stopped", p.sequence)
	}
	return timing{
		pack:       ready.Sub(start),
		publish:    sent.Sub(ready),
		throughAck: done.Sub(ready),
		rowCopy:    time.Duration(cycles) * 5 * time.Nanosecond / 16,
	}, nil
}

func report(stage string, samples []time.Duration) {
	slices.Sort(samples)
	n := len(samples)
	var sum time.Duration
	for _, d := range samples {
		sum += d
	}
	fmt.Printf("%-18s %8.1f %8.1f %8.1f %8.1f\n", stage, float64(sum)/float64(n)/1e3,
		float64(samples[(95*n-1)/100])/1e3, float64(samples[(99*n-1)/100])/1e3, float64(samples[n-1])/1e3)
}

func (p *probe) measure(n, fps int) error {
	packTime := make([]time.Duration, n)
	publish := make([]time.Duration, n)
	checked := make([]time.Duration, n)
	rowCopy := make([]time.Duration, n)
	var tick *time.Ticker
	label := "uncapped"
	if fps > 0 {
		tick = time.NewTicker(time.Second / time.Duration(fps))
		defer tick.Stop()
		label = fmt.Sprintf("%d fps", fps)
	}
	for i := 0; i < n; i++ {
		if tick != nil {
			<-tick.C
		}
		t, err := p.send(false)
		if err != nil {
			return err
		}
		packTime[i], publish[i], checked[i], rowCopy[i] = t.pack, t.publish, t.throughAck, t.rowCopy
	}
	fmt.Printf("%s: %d frames verified (us, including first frame)\n", label, n)
	fmt.Printf("%-18s %8s %8s %8s %8s\n", "stage", "mean", "p95", "p99", "max")
	report("pack", packTime)
	report("DDR + publish", publish)
	report("DDR through ack", checked)
	report("PRU1 copy/row", rowCopy)
	return nil
}

func run() (err error) {
	if len(os.Args) != 2 {
		return errors.New("use make run to load the verifier and pass the UIO descriptor")
	}
	fd, err := strconv.Atoi(os.Args[1])
	if err != nil {
		return err
	}
	const rw = syscall.PROT_READ | syscall.PROT_WRITE
	local, err := syscall.Mmap(fd, 0, 0x4000, rw, syscall.MAP_SHARED)
	if err != nil {
		return fmt.Errorf("map PRUSS: %w", err)
	}
	defer func() { err = errors.Join(err, syscall.Munmap(local)) }()
	// The UIO mmap offset selects a map by page index, not physical address.
	ddr, err := syscall.Mmap(fd, int64(os.Getpagesize()), 2*int(unsafe.Sizeof(bank{})), rw, syscall.MAP_SHARED)
	if err != nil {
		return fmt.Errorf("map DDR: %w", err)
	}
	defer func() { err = errors.Join(err, syscall.Munmap(ddr)) }()
	p := probe{
		box:   (*mailbox)(unsafe.Pointer(&local[0x3f00])),
		banks: (*[2]bank)(unsafe.Pointer(&ddr[0])),
	}
	if err := p.measure(100, 20); err != nil {
		return err
	}
	if err := p.measure(1000, 0); err != nil {
		return err
	}
	if _, err := p.send(true); err != nil {
		return err
	}
	fmt.Println("PRU1 detected the deliberate error at (63,63)")
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
