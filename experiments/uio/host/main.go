// Send two-panel RGB16 frames to the GPIO-free UIO experiments.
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

// Match Frame in firmware/pipeline.h and the mailbox in mailbox.h.
type bank [16][display.Size][4]display.RGB
type mailbox struct {
	ddr, published, checked, badPixel, copyCycles                 uint32
	refreshes, late, maxRow, maxPrep, prepared, prepCycles, fault uint32
}

type probe struct {
	box      *mailbox
	banks    *[2]bank
	sequence uint32
	pipeline bool
	scans    uint32
}

func pattern(frame *display.Frame, sequence uint32) {
	for y := range frame {
		for x := range frame[y] {
			r := uint16(sequence*7919) + uint16(y*display.Size+x)
			frame[y][x] = display.RGB{R: r, G: ^r, B: r ^ 0xa55a}
		}
	}
}

func halfSteps(frame *display.Frame, sequence uint32) {
	// PRU0 can predict all five planes from the sequence and scan number.
	v := uint16(sequence&15)<<12 | 0x800
	for y := range frame {
		for x := range frame[y] {
			frame[y][x] = display.RGB{R: v, G: v, B: v}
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
	if p.pipeline {
		halfSteps(&frame, p.sequence)
	} else {
		pattern(&frame, p.sequence)
	}
	if corrupt {
		frame[63][63].B ^= 0x1000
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
		if fault := atomic.LoadUint32(&p.box.fault); fault != 0 {
			if corrupt && p.pipeline && fault == 0x10000+15*64+63 {
				return timing{}, nil
			}
			return timing{}, fmt.Errorf("frame %d: PRU0 fault %#x", p.sequence, fault)
		}
		if time.Since(sent) > 250*time.Millisecond {
			return timing{}, fmt.Errorf("frame %d timed out, last checked %d", p.sequence, atomic.LoadUint32(&p.box.checked))
		}
	}
	done := time.Now()
	t := timing{pack: ready.Sub(start), publish: sent.Sub(ready), throughAck: done.Sub(ready)}
	if p.pipeline {
		if corrupt {
			return timing{}, errors.New("PRU0 accepted the corrupted bitplane")
		}
		scans := atomic.LoadUint32(&p.box.refreshes)
		if scans <= p.scans {
			return timing{}, fmt.Errorf("frame %d: no complete scan since ack %d", p.sequence, p.scans)
		}
		p.scans = scans
		return t, nil
	}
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
	t.rowCopy = time.Duration(cycles) * 5 * time.Nanosecond / 16
	return t, nil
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
	var first time.Time
	var firstScan uint32
	for i := 0; i < n; i++ {
		if tick != nil {
			<-tick.C
		}
		t, err := p.send(false)
		if err != nil {
			return err
		}
		if i == 0 {
			first, firstScan = time.Now(), p.scans
		}
		packTime[i], publish[i], checked[i], rowCopy[i] = t.pack, t.publish, t.throughAck, t.rowCopy
	}
	elapsed := time.Since(first).Seconds()
	fmt.Printf("%s: %d frames verified (us, including first frame)\n", label, n)
	fmt.Printf("%-18s %8s %8s %8s %8s\n", "stage", "mean", "p95", "p99", "max")
	report("pack", packTime)
	report("DDR + publish", publish)
	report("DDR through ack", checked)
	if p.pipeline {
		fmt.Printf("%.1f artwork fps, %.1f Hz refresh (%d scans between first and last ack)\n",
			float64(n-1)/elapsed, float64(p.scans-firstScan)/elapsed, p.scans-firstScan)
	} else {
		report("PRU1 copy/row", rowCopy)
	}
	return nil
}

func (p *probe) runPipeline() error {
	if err := p.measure(100, 20); err != nil {
		return err
	}
	if err := p.measure(200, 0); err != nil {
		return err
	}
	box := p.box
	if box.prepared < p.scans*16 || box.prepared > p.scans*16+2 || box.prepCycles == 0 {
		return fmt.Errorf("inconsistent counters: %d rows prepared, %d scans, %d cycles", box.prepared, p.scans, box.prepCycles)
	}
	fmt.Printf("%d scans, %d late rows, PRU0 max %.1f us, PRU1 mean %.1f us, max %.1f us per row\n",
		p.scans, box.late, float64(box.maxRow)/200, float64(box.prepCycles)/float64(box.prepared)/200, float64(box.maxPrep)/200)
	if _, err := p.send(true); err != nil {
		return err
	}
	fmt.Println("PRU0 detected the deliberate bitplane error at row 15, clock 63")
	return nil
}

func run() (err error) {
	if len(os.Args) != 2 && !(len(os.Args) == 3 && os.Args[2] == "pipeline") {
		return errors.New("use make run or make pipeline to load firmware and pass the UIO descriptor")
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
		box:      (*mailbox)(unsafe.Pointer(&local[0x3f00])),
		banks:    (*[2]bank)(unsafe.Pointer(&ddr[0])),
		pipeline: len(os.Args) == 3,
	}
	if p.pipeline {
		return p.runPipeline()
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
