package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"time"

	"github.com/jmacd/nerve/display"
)

// The diagonal must cross the seam. Bar counts identify the four lanes
// even if a panel is mirrored or upside down.
func layout(frame *display.Frame) {
	for y := range frame {
		for x := range frame[y] {
			if x == y {
				frame[y][x] = display.RGB{R: 24000, G: 24000, B: 24000}
			} else if x%16 >= 3 && x%16 < 13 && y < 4*(1+x/16) && y%4 < 2 {
				frame[y][x] = display.RGB{G: 16000}
			}
		}
	}
}

// Two slow waves move a warm band through a field of deep blue.
func draw(frame *display.Frame, t float64) {
	for y := range frame {
		v := float64(y) / display.Size
		crest := 0.5 + 0.33*math.Sin(2*math.Pi*v+t*0.3) + 0.15*math.Cos(t*0.5)
		for x := range frame[y] {
			u := float64(x) / display.Size
			warm := math.Exp(-24 * (u - crest) * (u - crest))
			cool := 0.5 + 0.5*math.Cos(5*u-3*v+t*0.4)
			frame[y][x] = display.RGB{
				R: uint16(54000 * warm),
				G: uint16(9500*warm + 9000*cool),
				B: uint16(42000 * cool * (1 - warm)),
			}
		}
	}
}

func run() (err error) {
	mode := flag.String("mode", "gradient", "gradient, spirals, layout, or dark")
	flag.Parse()
	var frame display.Frame
	var duration time.Duration
	var scene *spirals
	var midi *midiInput
	switch *mode {
	case "dark":
		duration = 2 * time.Second
	case "layout":
		duration = 15 * time.Second
	case "gradient":
		duration = 30 * time.Second
	case "spirals":
		duration = 30 * time.Second
		scene = newSpirals()
		if path := os.Getenv("NERVE_MIDI"); path != "" {
			midi, err = openMIDI(path)
			if err != nil {
				return err
			}
			defer func() {
				err = errors.Join(err, midi.close())
			}()
		}
	default:
		return fmt.Errorf("unknown mode %q", *mode)
	}
	d, err := display.Open()
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, d.Close())
	}()

	first, err := d.Present(&frame)
	if err != nil {
		return err
	}
	if *mode == "layout" {
		layout(&frame)
	}
	start := time.Now()
	tick := time.NewTicker(time.Second / 20)
	defer tick.Stop()
	uploads := 0
	for elapsed := time.Since(start); elapsed < duration; elapsed = time.Since(start) {
		switch *mode {
		case "gradient":
			draw(&frame, elapsed.Seconds())
		case "spirals":
			if midi != nil {
				if err := midi.poll(scene.control); err != nil {
					_, blankErr := d.Present(&display.Frame{})
					return errors.Join(err, blankErr)
				}
			}
			scene.draw(&frame, elapsed.Seconds(), duration.Seconds())
		}
		if _, err := d.Present(&frame); err != nil {
			return err
		}
		uploads++
		<-tick.C
	}
	last, err := d.Present(&display.Frame{})
	if err != nil {
		return err
	}
	seconds := time.Since(start).Seconds()
	fmt.Printf("%.1f artwork fps, %.1f refresh Hz, %d late rows, max row %.1f us, max preparation %.1f us\n",
		float64(uploads)/seconds, float64(last.Refreshes-first.Refreshes)/seconds,
		last.LateRows, float64(last.MaxRowCycles)/200, float64(last.MaxPrepCycles)/200)
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
