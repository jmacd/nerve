package display

import (
	"fmt"
	"time"

	"github.com/jmacd/nerve/internal/uio"
)

type uioDisplay struct {
	link   *uio.Link
	packed uio.Bank
	last   uio.Report
}

func (d *Display) uploadUIO(frame *Frame) error {
	var start, ready time.Time
	if d.Profile {
		start = time.Now()
	}
	bank := &d.uio.packed
	for row := range bank {
		for y := range bank[row] {
			for lane := range bank[row][y] {
				x := row + 16*lane
				p := frame[y][x]
				if d.correction != nil {
					p = d.correction.pixel(x, p)
				}
				bank[row][y][lane] = p
			}
		}
	}
	if d.Profile {
		ready = time.Now()
	}
	if err := d.uio.link.Publish(bank); err != nil {
		return err
	}
	if d.Profile {
		d.timing = Timing{UIO: true, Pack: ready.Sub(start), Write: time.Since(ready)}
	}
	d.pending = true
	return nil
}

func (d *Display) waitUIO() (Stats, error) {
	var start time.Time
	if d.Profile {
		start = time.Now()
	}
	r, err := d.uio.link.Wait()
	if err != nil {
		return Stats{}, err
	}
	prev := d.uio.last
	if r.Refreshes == prev.Refreshes || r.Prepared-r.Refreshes*16 > 2 {
		return Stats{}, fmt.Errorf("inconsistent UIO reply: %d scans, %d rows prepared", r.Refreshes, r.Prepared)
	}
	d.uio.last = r
	stats := Stats{Refreshes: r.Refreshes, LateRows: r.Late, MaxRowCycles: r.MaxRow, MaxPrepCycles: r.MaxPrep}
	if d.Profile {
		stats.Timing = d.timing
		stats.Timing.Ack = time.Since(start)
		// PRU1 accumulates 32-bit counters. Subtract before widening so
		// long-running players can cross a wrap between two replies.
		stats.Timing.Rows = r.Prepared - prev.Prepared
		stats.Timing.PrepCycles = r.PrepCycles - prev.PrepCycles
	}
	return stats, nil
}
