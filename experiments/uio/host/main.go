// Send two-panel RGB16 frames to the UIO experiments.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/jmacd/nerve/display"
	"github.com/jmacd/nerve/internal/uio"
)

type probe struct {
	link     *uio.Link
	sequence uint32
	mode     string
	last     uio.Report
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

func pack(dst *uio.Bank, frame *display.Frame) {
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
	var packed uio.Bank
	if p.mode == "pipeline" {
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
	if err := p.link.Publish(&packed); err != nil {
		return timing{}, err
	}
	sent := time.Now()
	reply, err := p.link.Wait()
	if err != nil {
		if corrupt && p.mode == "pipeline" && errors.Is(err, uio.Fault(0x10000+15*64+63)) {
			return timing{}, nil
		}
		return timing{}, err
	}
	done := time.Now()
	t := timing{pack: ready.Sub(start), publish: sent.Sub(ready), throughAck: done.Sub(ready)}
	if p.mode != "verify" {
		if corrupt {
			return timing{}, errors.New("PRU0 accepted the corrupted bitplane")
		}
		if reply.Refreshes <= p.last.Refreshes {
			return timing{}, fmt.Errorf("frame %d: no complete scan since ack %d", p.sequence, p.last.Refreshes)
		}
		p.last = reply
		return t, nil
	}
	bad := reply.BadPixel
	if corrupt {
		if bad != 4096 {
			return timing{}, fmt.Errorf("expected injected error at pixel 4096, got %d", bad)
		}
		return timing{}, nil
	}
	if bad != 0 {
		return timing{}, fmt.Errorf("frame %d: mismatch at pixel %d", p.sequence, bad)
	}
	cycles := reply.CopyCycles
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
			first, firstScan = time.Now(), p.last.Refreshes
		}
		packTime[i], publish[i], checked[i], rowCopy[i] = t.pack, t.publish, t.throughAck, t.rowCopy
	}
	elapsed := time.Since(first).Seconds()
	fmt.Printf("%s, %s: %d frames acknowledged (us, including first frame)\n", p.mode, label, n)
	fmt.Printf("%-18s %8s %8s %8s %8s\n", "stage", "mean", "p95", "p99", "max")
	report("pack", packTime)
	report("DDR + publish", publish)
	report("DDR through ack", checked)
	if p.mode != "verify" {
		fmt.Printf("%.1f artwork fps, %.1f Hz refresh (%d scans between first and last ack)\n",
			float64(n-1)/elapsed, float64(p.last.Refreshes-firstScan)/elapsed, p.last.Refreshes-firstScan)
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
	r := p.last
	if r.Prepared < r.Refreshes*16 || r.Prepared > r.Refreshes*16+2 || r.PrepCycles == 0 {
		return fmt.Errorf("inconsistent counters: %d rows prepared, %d scans, %d cycles", r.Prepared, r.Refreshes, r.PrepCycles)
	}
	fmt.Printf("%d scans, %d late rows, PRU0 max %.1f us, PRU1 mean %.1f us, max %.1f us per row\n",
		r.Refreshes, r.Late, float64(r.MaxRow)/200, float64(r.PrepCycles)/float64(r.Prepared)/200, float64(r.MaxPrep)/200)
	if p.mode == "pipeline" {
		if _, err := p.send(true); err != nil {
			return err
		}
		fmt.Println("PRU0 detected the deliberate bitplane error at row 15, clock 63")
	}
	return nil
}

func run() (err error) {
	mode := "verify"
	if len(os.Args) == 3 {
		mode = os.Args[2]
	} else if len(os.Args) != 2 {
		return errors.New("use make run, pipeline, scan or stress to launch the experiment")
	}
	switch mode {
	case "verify", "pipeline", "scan", "stress":
	default:
		return fmt.Errorf("unknown UIO experiment %q", mode)
	}
	fd, err := strconv.Atoi(os.Args[1])
	if err != nil {
		return err
	}
	link, err := uio.Open(fd)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, link.Close()) }()
	p := probe{link: link, mode: mode}
	if p.mode != "verify" {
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
