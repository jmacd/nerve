package main

import (
	"math"

	"github.com/jmacd/nerve/display"
	"github.com/jmacd/nerve/graphics"
	"github.com/jmacd/nerve/play"
)

type voice struct {
	field                   *graphics.Spiral
	speed, twist, hue, warp play.Parameter
}

func (v *voice) advance(dt, speed, twist, hue, warp float64) {
	// Integrate the speed so stopping or reversing keeps the current phase.
	v.field.Phase = math.Mod(v.field.Phase+dt*v.speed.Step(dt, speed), 1)
	v.field.Twist = v.twist.Step(dt, twist)
	v.field.Warp = v.warp.Step(dt, warp)
	v.field.SetHue(v.hue.Step(dt, hue))
}

type spirals struct {
	warm, cool voice
	mix, light play.Parameter
	last       float64
}

func newSpirals() *spirals {
	return &spirals{
		warm: voice{field: graphics.NewSpiral(display.Size, 3, -0.19, 0.08)},
		cool: voice{field: graphics.NewSpiral(display.Size, 2, 0.19, -0.08)},
	}
}

func (s *spirals) draw(frame *display.Frame, t, duration float64) {
	dt := t - s.last
	s.last = t
	s.warm.advance(dt,
		0.11+0.05*math.Sin(0.21*t), 1.2+0.45*math.Sin(0.13*t),
		30+30*math.Sin(0.19*t), 0.10+0.08*math.Cos(0.27*t))
	s.cool.advance(dt,
		-0.09+0.05*math.Cos(0.17*t), -1.3+0.55*math.Cos(0.16*t),
		235+40*math.Cos(0.15*t), 0.12+0.09*math.Sin(0.22*t))
	mix := s.mix.Step(dt, 0.5+0.32*math.Sin(0.24*t))
	// Ease into and out of black over the first and last two seconds.
	fade := min(1, t/2, (duration-t)/2)
	scale := 65535 * s.light.Step(dt, 0.85) * fade * fade * (3 - 2*fade)
	for y := range frame {
		for x := range frame[y] {
			a := s.warm.field.At(x, y)
			b := s.cool.field.At(x, y)
			c := a.Mix(b, mix)
			frame[y][x] = display.RGB{
				R: uint16(scale*c.R + 0.5),
				G: uint16(scale*c.G + 0.5),
				B: uint16(scale*c.B + 0.5),
			}
		}
	}
}
