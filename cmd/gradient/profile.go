package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/jmacd/nerve/display"
)

type frameTimes struct {
	draw, pacing, frame time.Duration
	delivery            display.Timing
}

type profile struct {
	frames []frameTimes
}

func (p *profile) report() {
	n := len(p.frames)
	var rows, prepare, copied, dither, receive uint64
	for _, f := range p.frames {
		t := f.delivery
		rows += uint64(t.Rows)
		prepare += uint64(t.PrepCycles)
		copied += uint64(t.CopyCycles)
		dither += uint64(t.DitherCycles)
		receive += uint64(t.ReceiveCycles)
	}
	fmt.Printf("ARM wall time (ms, %d frames)\n", n)
	fmt.Printf("%-14s %8s %8s %8s %8s\n", "stage", "min", "mean", "p95", "max")
	samples := make([]float64, n)
	printStage := func(stage string, duration func(frameTimes) time.Duration) {
		var sum float64
		for j, frame := range p.frames {
			samples[j] = float64(duration(frame)) / float64(time.Millisecond)
			sum += samples[j]
		}
		slices.Sort(samples)
		fmt.Printf("%-14s %8.3f %8.3f %8.3f %8.3f\n",
			stage, samples[0], sum/float64(n), samples[(95*n-1)/100], samples[n-1])
	}
	printStage("input + draw", func(f frameTimes) time.Duration { return f.draw })
	printStage("pack", func(f frameTimes) time.Duration { return f.delivery.Pack })
	write := "RPMsg writes"
	if p.frames[0].delivery.UIO {
		write = "DDR publish"
	}
	printStage(write, func(f frameTimes) time.Duration { return f.delivery.Write })
	printStage("ack wait", func(f frameTimes) time.Duration { return f.delivery.Ack })
	printStage("work", func(f frameTimes) time.Duration { return f.frame - f.pacing })
	printStage("pacing", func(f frameTimes) time.Duration { return f.pacing })
	printStage("frame", func(f frameTimes) time.Duration { return f.frame })

	// Preparation and reception run concurrently with the host and PRU0.
	perRow := 1 / (200 * float64(rows))
	if p.frames[0].delivery.UIO {
		fmt.Printf("PRU1 mean us/row (%d rows): total %.2f\n", rows, float64(prepare)*perRow)
		return
	}
	fmt.Printf("PRU1 mean us/row (%d rows): DDR copy %.2f, dither %.2f, bitplanes + overhead %.2f, total %.2f\n",
		rows, float64(copied)*perRow, float64(dither)*perRow,
		float64(prepare-copied-dither)*perRow, float64(prepare)*perRow)
	fmt.Printf("PRU1 receive + store: %.3f ms/upload\n", float64(receive)/(200000*float64(n)))
}
