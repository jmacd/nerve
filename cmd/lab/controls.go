package main

import (
	"fmt"
	"log"
	"math"
	"time"

	"github.com/jmacd/nerve/display"
	"github.com/jmacd/nerve/internal/launch"
	"github.com/jmacd/nerve/play"
)

const (
	artPage = iota
	rgbPage
	trimPage
	finePage
)

var pages = [...]string{"pattern", "exposure", "strip RGB", "fine strip RGB"}

const saveHold = 2 * time.Second

type desk struct {
	patterns                        [8]pattern
	id, page                        int
	saved, target, live             display.Calibration
	center                          [8][3]float64
	speed, rate, response           float64
	frozen, neutral, compare, muted bool
	saveStart                       time.Time
	saveKey                         byte
	saveRequested                   bool
	pickup                          [32]pickup
	fader                           int
	indicatorUntil                  time.Time
}

func newDesk(c display.Calibration, id int) *desk {
	d := &desk{saved: c, target: c, live: c, id: id, speed: 1, rate: 1, response: 0.12}
	for i := range d.patterns {
		d.patterns[i].init(i)
	}
	return d
}

// A knob takes over when it reaches or crosses the recalled setting.
type pickup struct {
	active, seen bool
	last         byte
}

type binding struct {
	value         *float64
	min, mid, max float64
}

func (b binding) at(v byte) float64 {
	if v <= 64 {
		return b.min + (b.mid-b.min)*float64(v)/64
	}
	return b.mid + (b.max-b.mid)*float64(v-64)/63
}

func (b binding) position() byte {
	if *b.value <= b.mid {
		return byte(math.Round(64 * (*b.value - b.min) / (b.mid - b.min)))
	}
	return byte(64 + math.Round(63*(*b.value-b.mid)/(b.max-b.mid)))
}

func (d *desk) pickupAt(i int, b binding) byte {
	if d.page == rgbPage && i < 24 {
		return 8*byte(*b.value) + 4
	}
	return b.position()
}

func (d *desk) bind(i int) binding {
	switch i {
	case 24:
		return binding{&d.target.Brightness, 0, 0.5, 1}
	case 25, 26, 27:
		return binding{&d.target.Gain[i-25], 0.5, 1, 1.5}
	case 28:
		return binding{&d.target.Saturation, 0, 1, 2}
	case 29:
		return binding{&d.target.Gamma, 0.5, 1, 2}
	case 30:
		return binding{&d.speed, 0, 1, 2}
	case 31:
		return binding{&d.response, 0, 0.12, 1}
	}
	row, col := i/8, i%8
	p := &d.patterns[d.id]
	switch d.page {
	case artPage:
		if d.id == spirals {
			if col < 2 || (row == 0 && col < 5) {
				return binding{&p.knobs[i], 0, 0.5, 1}
			}
		} else if col == 0 || (i == 1 && d.id != solid) {
			return binding{&p.knobs[i], 0, 0.5, 1}
		}
	case rgbPage:
		if col < 3 && d.id != spirals {
			return binding{&p.digits[3*row+col], 0, 8, 15}
		}
	case trimPage:
		return binding{&d.target.Strips[col][row], 0.75, 1, 1.25}
	case finePage:
		v := d.center[col][row]
		return binding{&d.target.Strips[col][row], v - 0.025, v, v + 0.025}
	}
	return binding{}
}

func (d *desk) control(cc, v byte) {
	var i int
	switch {
	case cc >= 13 && cc <= 20:
		i = int(cc - 13)
	case cc >= 29 && cc <= 36:
		i = 8 + int(cc-29)
	case cc >= 49 && cc <= 56:
		i = 16 + int(cc-49)
	case cc >= 77 && cc <= 84:
		i = 24 + int(cc-77)
	default:
		return
	}
	b := d.bind(i)
	if b.value == nil {
		return
	}
	p := &d.pickup[i]
	want := d.pickupAt(i, b)
	digit := d.page == rgbPage && i < 24
	if i >= 24 {
		d.fader = i
		d.indicatorUntil = time.Now().Add(time.Second)
	}
	if !p.active {
		crossed := p.seen && ((p.last <= want && v >= want) || (p.last >= want && v <= want))
		p.active = crossed || v == want || (digit && v/8 == want/8)
		if !p.seen {
			log.Printf("CC %d: pickup %d, received %d", cc, want, v)
		}
	}
	p.last, p.seen = v, true
	if !p.active {
		return
	}
	pat := &d.patterns[d.id]
	if digit {
		*b.value = float64(v / 8)
		pat.pickColor()
		return
	}
	*b.value = b.at(v)
	if i < 24 && d.page == finePage {
		*b.value = max(0.75, min(1.25, *b.value))
	}
	if d.page == artPage && d.id != spirals && i < 24 && i%8 == 0 {
		pat.pickDigits()
	}
}

// Notes on each pad row come in two groups of four on User 1.
func (d *desk) note(key byte, down bool) {
	switch {
	case key >= 41 && key <= 44, key >= 57 && key <= 60:
		if !down {
			return
		}
		d.id = int(key - 41)
		if key >= 57 {
			d.id -= 12
		}
		if d.page == artPage || d.page == rgbPage {
			clear(d.pickup[:24])
		}
		log.Printf("%s: %s", names[d.id], pages[d.page])
	case key >= 73 && key <= 76:
		if !down {
			return
		}
		d.page = int(key - 73)
		d.center = d.target.Strips
		clear(d.pickup[:24])
		log.Printf("%s: %s", names[d.id], pages[d.page])
	case key == 89:
		if down {
			d.frozen = !d.frozen
		}
	case key == 90:
		d.neutral = down
	case key == 91:
		d.compare = down
	case key == 92 || key == 108:
		if down && d.saveStart.IsZero() {
			d.saveKey = key
			d.saveStart = time.Now()
		} else if !down && key == d.saveKey && !d.saveStart.IsZero() {
			d.saveRequested = time.Since(d.saveStart) >= saveHold
			d.saveStart = time.Time{}
			if !d.saveRequested {
				if d.id != spirals {
					rgb := d.patterns[d.id].rgb()
					log.Printf("%s source RGB (us at 200 Hz): %.4f %.4f %.4f",
						names[d.id], rgb[0]/4096, rgb[1]/4096, rgb[2]/4096)
				}
				log.Printf("working calibration: %+v", d.target)
			}
		}
	case key == 106:
		if down {
			d.muted = !d.muted
			log.Printf("blackout: %t", d.muted)
		}
	case key == 105 || key == 107:
		if down {
			if key == 105 {
				d.target = display.Neutral()
				log.Print("reset working calibration to neutral")
			} else {
				d.target = d.saved
				log.Print("restored saved calibration")
			}
			d.center = d.target.Strips
			clear(d.pickup[:])
		}
	}
}

func (d *desk) lights() launch.Lights {
	var l launch.Lights
	for i := range l {
		l[i] = launch.Off
	}
	l[24+d.id] = launch.Green
	for i := range d.pickup {
		// Faders borrow their pattern pad for one second.
		if i >= 24 && (i != d.fader || time.Now().After(d.indicatorUntil)) {
			continue
		}
		b := d.bind(i)
		if b.value == nil {
			continue
		}
		p := d.pickup[i]
		switch {
		case p.active:
			l[i] = launch.Green
		case !p.seen:
			l[i] = launch.Dim
		case p.last < d.pickupAt(i, b):
			l[i] = launch.Amber
		default:
			l[i] = launch.Red
		}
	}
	l[32+d.page] = launch.Amber
	if d.frozen {
		l[36] = launch.Amber
	}
	if d.neutral {
		l[37] = launch.Red
	}
	if d.compare {
		l[38] = launch.Green
	}
	if d.muted {
		l[41] = launch.Amber
	}
	switch {
	case !d.saveStart.IsZero():
		l[39] = launch.Amber
		if time.Since(d.saveStart) >= saveHold {
			l[39] = launch.Green
		}
	case d.target != d.saved:
		l[39] = launch.Red
	default:
		l[39] = launch.Dim
	}
	return l
}

func (d *desk) save(path string) error {
	if !d.saveRequested {
		return nil
	}
	d.saveRequested = false
	if err := d.target.Save(path); err != nil {
		return fmt.Errorf("save calibration: %w", err)
	}
	d.saved = d.target
	log.Printf("saved calibration to %s", path)
	return nil
}

func (d *desk) advance(dt float64) (display.Calibration, float64, float64) {
	amount := play.Glide(dt, d.response)
	step := func(x, y float64) float64 { return approach(x, y, amount) }
	d.rate = step(d.rate, d.speed)
	d.live.Brightness = step(d.live.Brightness, d.target.Brightness)
	d.live.Saturation = step(d.live.Saturation, d.target.Saturation)
	d.live.Gamma = step(d.live.Gamma, d.target.Gamma)
	for ch := range d.live.Gain {
		d.live.Gain[ch] = step(d.live.Gain[ch], d.target.Gain[ch])
		for i := range d.live.Strips {
			d.live.Strips[i][ch] = step(d.live.Strips[i][ch], d.target.Strips[i][ch])
		}
	}
	c := d.live
	if d.compare {
		c = d.saved
	}
	if d.neutral {
		c = display.Neutral()
	}
	if d.frozen {
		dt = 0
	}
	return c, dt * d.rate, amount
}
