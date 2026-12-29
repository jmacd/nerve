// Package play turns modulation and live input into continuous controls.
package play

import "math"

// Glide is the fraction of a parameter change to apply this frame.
func Glide(dt, response float64) float64 {
	if response == 0 {
		return 1
	}
	return -math.Expm1(-dt / response)
}

// A Parameter follows its modulation until the first live adjustment.
// Set and Step run on the animation thread, in the parameter's own units.
type Parameter struct {
	value, target float64
	started, live bool
}

func (p *Parameter) Set(target float64) {
	p.target, p.live = target, true
}

// Step advances by dt seconds. Use elapsed time so a missed frame doesn't
// change how long a knob takes to settle.
func (p *Parameter) Step(dt, modulation float64) float64 {
	if !p.started {
		p.value, p.started = modulation, true
	}
	if !p.live {
		p.target = modulation
	}
	const response = 0.12
	p.value += (p.target - p.value) * Glide(dt, response)
	return p.value
}
