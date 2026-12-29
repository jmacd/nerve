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
	"github.com/jmacd/nerve/internal/launch"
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

const (
	purpleHold   = 10 * time.Second
	purplePeriod = purpleHold + 2*time.Second
)

// Show both lanes, then each 16-column half of both panels separately.
// Red and blue use exactly 3 and 6 us at 200 Hz, 2 and 4 us at matched 300 Hz.
func purple(frame *display.Frame, elapsed time.Duration) {
	var line [display.Size]display.RGB
	if elapsed%purplePeriod < purpleHold {
		stage := int(elapsed / purplePeriod)
		for x := range line {
			lane := 1 + (x%32)/16
			if stage == 0 || stage == lane {
				line[x] = display.RGB{R: 3 << 12, B: 6 << 12}
			}
		}
	}
	for y := range frame {
		frame[y] = line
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
	mode := flag.String("mode", "gradient", "gradient, spirals, layout, purple, or dark")
	fps := flag.Int("fps", 20, "artwork frames per second (0 for uncapped)")
	profiling := flag.Bool("profile", false, "report stage timings (requires profiled PRU1 firmware)")
	pipeline := flag.Bool("pipeline", true, "draw the next frame before waiting for acknowledgement")
	flag.Parse()
	if *fps < 0 || *fps > 200 {
		return fmt.Errorf("fps must be 0 (uncapped) or 1 to 200")
	}
	var frame display.Frame
	var duration time.Duration
	var scene *spirals
	var midi *launch.Port
	switch *mode {
	case "dark":
		duration = 2 * time.Second
	case "layout":
		duration = 15 * time.Second
	case "purple":
		duration = 2*purplePeriod + purpleHold
	case "gradient":
		duration = 30 * time.Second
	case "spirals":
		duration = 30 * time.Second
		scene = newSpirals()
		if path := os.Getenv("NERVE_MIDI"); path != "" {
			midi, err = launch.Open(path, false)
			if err != nil {
				return err
			}
			defer func() {
				err = errors.Join(err, midi.Close())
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
	if path := os.Getenv("NERVE_CALIBRATION"); path != "" {
		c, err := display.LoadCalibration(path)
		if err != nil {
			return err
		}
		if err := d.SetCalibration(c); err != nil {
			return err
		}
	}

	var timings profile
	if *profiling {
		d.Profile = true
		timings.frames = make([]frameTimes, 0, 200*int(duration/time.Second))
	}
	first, err := d.Present(&frame)
	if err != nil {
		return err
	}
	refreshStart := time.Now()
	if *mode == "layout" {
		layout(&frame)
	}
	// One upload is outstanding at most. Its reply always belongs to the
	// last submitted frame, even when the next one is already drawn.
	wait := func() error {
		stats, err := d.Wait()
		if err == nil && *profiling {
			timings.frames[len(timings.frames)-1].delivery = stats.Timing
		}
		return err
	}
	var tick *time.Ticker
	if *fps > 0 {
		tick = time.NewTicker(time.Second / time.Duration(*fps))
		defer tick.Stop()
	}
	start := time.Now()
	now := start
	uploads := 0
	var inputErr error
	for now.Sub(start) < duration {
		elapsed := now.Sub(start)
		var renderStart time.Time
		if *profiling {
			renderStart = time.Now()
		}
		if midi != nil {
			if inputErr = midi.Poll(scene.control, nil); inputErr != nil {
				break
			}
		}
		switch *mode {
		case "purple":
			purple(&frame, elapsed)
		case "gradient":
			draw(&frame, elapsed.Seconds())
		case "spirals":
			scene.draw(&frame, elapsed.Seconds(), duration.Seconds())
		}
		var render time.Duration
		if *profiling {
			render = time.Since(renderStart)
		}
		if *pipeline && uploads > 0 {
			if err := wait(); err != nil {
				return err
			}
		}
		if err := d.Upload(&frame); err != nil {
			return err
		}
		if *profiling {
			timings.frames = append(timings.frames, frameTimes{draw: render})
		}
		if !*pipeline {
			if err := wait(); err != nil {
				return err
			}
		}
		uploads++
		var waitStart time.Time
		if tick != nil {
			if *profiling {
				waitStart = time.Now()
			}
			<-tick.C
		}
		end := time.Now()
		if *profiling {
			f := &timings.frames[uploads-1]
			if tick != nil {
				f.pacing = end.Sub(waitStart)
			}
			f.frame = end.Sub(now)
		}
		now = end
	}
	if *pipeline && uploads > 0 {
		if err := wait(); err != nil {
			return errors.Join(inputErr, err)
		}
		// Include draining the last upload in throughput, but not the blank.
		end := time.Now()
		if *profiling {
			timings.frames[uploads-1].frame += end.Sub(now)
		}
		now = end
	}
	last, err := d.Present(&display.Frame{})
	if err != nil || inputErr != nil {
		return errors.Join(inputErr, err)
	}
	refreshSeconds := time.Since(refreshStart).Seconds()
	fmt.Printf("%.1f artwork fps, %.1f refresh Hz, %d late rows, max row %.1f us, max preparation %.1f us\n",
		float64(uploads)/now.Sub(start).Seconds(), float64(last.Refreshes-first.Refreshes)/refreshSeconds,
		last.LateRows, float64(last.MaxRowCycles)/200, float64(last.MaxPrepCycles)/200)
	if *profiling {
		timings.report()
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
