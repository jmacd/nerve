// Command lab plays the same artwork with or without a Launch Control XL.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/jmacd/nerve/display"
	"github.com/jmacd/nerve/graphics"
	"github.com/jmacd/nerve/internal/launch"
)

func run() (err error) {
	mode := flag.String("mode", "lab", "lab (live MIDI) or play (saved calibration, no controller)")
	fps := flag.Int("fps", 20, "artwork frames per second")
	duration := flag.Duration("duration", 0, "stop after this duration (0 runs until interrupted)")
	flag.Parse()
	if *mode != "lab" && *mode != "play" {
		return fmt.Errorf("unknown mode %q", *mode)
	}
	if *fps < 1 || *fps > 200 || *duration < 0 {
		return fmt.Errorf("use 1-200 fps and a non-negative duration")
	}
	live := *mode == "lab"
	patternName := os.Getenv("NERVE_PATTERN")
	if patternName == "" {
		patternName = "spirals"
		if live {
			patternName = "solid"
		}
	}
	id := slices.Index(names[:], patternName)
	if id < 0 {
		return fmt.Errorf("unknown NERVE_PATTERN %q; choose from %v", patternName, names)
	}

	path := os.Getenv("NERVE_CALIBRATION")
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		path = filepath.Join(dir, "nerve", "calibration.json")
	}
	c, err := display.LoadCalibration(path)
	if errors.Is(err, os.ErrNotExist) && live {
		c = display.Neutral()
		log.Printf("no calibration at %s; starting neutral", path)
	} else if err != nil {
		return err
	} else {
		log.Printf("loaded calibration from %s", path)
	}
	desk := newDesk(c, id)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	var midi *launch.Port
	if live {
		device := os.Getenv("NERVE_MIDI")
		if device == "" {
			return fmt.Errorf("set NERVE_MIDI to the Launch Control XL raw MIDI device")
		}
		midi, err = launch.Open(device, true)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, midi.Close()) }()
	}
	fields := [2]*graphics.Spiral{
		graphics.NewSpiral(display.Size, 3, -0.19, 0.08),
		graphics.NewSpiral(display.Size, 2, 0.19, -0.08),
	}
	out, err := display.Open()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	var frame display.Frame
	if _, err = out.Present(&frame); err != nil {
		return err
	}

	log.Printf("%s: %s, %d fps; interrupt to stop", *mode, patternName, *fps)
	tick := time.NewTicker(time.Second / time.Duration(*fps))
	defer tick.Stop()
	start := time.Now()
	last := start
	pending := false
	var stats display.Stats
loop:
	for ctx.Err() == nil {
		now := time.Now()
		if *duration > 0 && now.Sub(start) >= *duration {
			break
		}
		if live {
			if err = midi.Poll(desk.control, desk.note); err != nil {
				break
			}
			if err = desk.save(path); err != nil {
				break
			}
			if err = midi.Show(desk.lights()); err != nil {
				break
			}
		}
		cal, dt, amount := desk.advance(now.Sub(last).Seconds())
		last = now
		if desk.muted {
			frame = display.Frame{}
		} else {
			desk.patterns[desk.id].draw(&frame, desk.id, dt, amount, fields)
		}
		if pending {
			stats, err = out.Wait()
			if err != nil {
				return err
			}
			pending = false
		}
		if err = out.SetCalibration(cal); err != nil {
			break
		}
		if err = out.Upload(&frame); err != nil {
			return err
		}
		pending = true
		select {
		case <-ctx.Done():
			break loop
		case <-tick.C:
		}
	}
	if pending {
		var waitErr error
		stats, waitErr = out.Wait()
		if waitErr != nil {
			return errors.Join(err, waitErr)
		}
	}
	_, blankErr := out.Present(&display.Frame{})
	log.Printf("stopped after %d refreshes, %d late rows", stats.Refreshes, stats.LateRows)
	return errors.Join(err, blankErr)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
