package main

import (
	"math"

	"github.com/jmacd/nerve/display"
	"github.com/jmacd/nerve/graphics"
	"github.com/lucasb-eyer/go-colorful"
)

const (
	solid = iota
	ramp
	fade
	lanes
	checks
	wave
	spirals
	clouds
)

var names = [...]string{"solid", "ramp", "fade", "lanes", "checks", "wave", "spirals", "clouds"}

// Positions are indexed like the XL's three rows of knobs. The RGB page
// splits each 12-bit intensity into three independently adjustable digits.
type pattern struct {
	knobs, current [24]float64
	digits         [9]float64
	color          [3]float64
	t              float64
}

func (p *pattern) init(id int) {
	p.digits[0], p.digits[2] = 3, 6
	p.color = p.rgb()
	p.pickColor()
	p.knobs[1] = 0.5
	if id == lanes {
		p.knobs[1] = 0
	}
	if id == spirals {
		p.knobs = [24]float64{
			0.64, 0.39, 0.38, 0.44, 0.5,
			8: 0.72, 9: 0.26,
			16: 0.08, 17: 0.66,
		}
	}
	p.current = p.knobs
}

func (p *pattern) rgb() [3]float64 {
	var rgb [3]float64
	for ch := range rgb {
		rgb[ch] = 4096*p.digits[ch] + 256*p.digits[ch+3] + 16*p.digits[ch+6]
	}
	return rgb
}

func (p *pattern) pickColor() {
	v := p.rgb()
	p.knobs[0], p.knobs[8], p.knobs[16] = colorful.LinearRgb(v[0]/65535, v[1]/65535, v[2]/65535).Okhsl()
	p.knobs[0] /= 360
	for _, i := range [...]int{0, 8, 16} {
		p.knobs[i] = min(1, max(0, p.knobs[i]))
	}
}

func (p *pattern) pickDigits() {
	r, g, b := colorful.Okhsl(p.knobs[0]*360, p.knobs[8], p.knobs[16]).Clamped().LinearRgb()
	for ch, v := range [3]float64{r, g, b} {
		level := uint16(65535*v + 0.5)
		p.digits[ch] = float64(level >> 12)
		p.digits[ch+3] = float64((level >> 8) & 15)
		p.digits[ch+6] = float64((level >> 4) & 15)
	}
}

func approach(a, b, amount float64) float64 {
	if amount == 1 || math.Abs(b-a) < 1e-7 {
		return b
	}
	return a + (b-a)*amount
}

func (p *pattern) draw(dst *display.Frame, id int, dt, amount float64, fields [2]*graphics.Spiral) {
	for i, v := range p.knobs {
		p.current[i] = approach(p.current[i], v, amount)
	}
	if id == spirals {
		p.drawSpirals(dst, dt, fields)
		return
	}
	for i, v := range p.rgb() {
		p.color[i] = approach(p.color[i], v, amount)
	}
	shape := p.current[1]
	if id == fade {
		dt /= 2 + 56*shape
	}
	p.t += dt
	t := p.t
	fadeLevel := 1 - math.Abs(1-math.Mod(t, 2))
	width := 1 + int(shape*15)
	for y := range dst {
		for x := range dst[y] {
			u, v := float64(x)/63, float64(y)/63
			level := 1.0
			switch id {
			case ramp:
				level = (1-shape)*u + shape*v
			case fade:
				level = fadeLevel
			case lanes:
				if shape >= 1.0/3 && (x%32 < 16) != (shape < 2.0/3) {
					level = 0
				}
			case checks:
				if (x/width+y/width)%2 != 0 {
					level = 0
				}
			case wave:
				level = 0.5 + 0.5*math.Cos(2*math.Pi*((1+4*shape)*u+0.24*math.Sin(5*v+0.3*t))-t)
			case clouds:
				a := u*(4+15*shape) + 0.25*t
				b := v*(4+15*shape) - 0.18*t
				level = 0.5 + 0.25*math.Sin(a+math.Cos(b)) + 0.25*math.Cos(b+math.Sin(a*1.7))
			}
			dst[y][x] = display.RGB{
				R: uint16(p.color[0]*level + 0.5),
				G: uint16(p.color[1]*level + 0.5),
				B: uint16(p.color[2]*level + 0.5),
			}
		}
	}
}

func (p *pattern) drawSpirals(dst *display.Frame, dt float64, fields [2]*graphics.Spiral) {
	k := &p.current
	for i, s := range fields {
		s.Phase = math.Mod(s.Phase+dt*0.8*(k[i]-0.5), 1)
		s.Twist = (k[8+i] - 0.5) * 5
		s.Warp = k[2+i] * 0.35
		s.SetHue(360 * k[16+i])
	}
	for y := range dst {
		for x := range dst[y] {
			c := fields[0].At(x, y).Mix(fields[1].At(x, y), k[4])
			dst[y][x] = display.RGB{R: uint16(65535*c.R + 0.5), G: uint16(65535*c.G + 0.5), B: uint16(65535*c.B + 0.5)}
		}
	}
}
