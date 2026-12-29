package main

// Launch Control XL, user template 1. The first two strips control the
// two voices; faders three and four control the whole composition.
func (s *spirals) control(cc, value byte) {
	v := &s.warm
	if cc%2 == 0 {
		v = &s.cool
	}
	unit := float64(value) / 127
	switch cc {
	case 13, 14:
		v.speed.Set((float64(value) - 64) / 160)
	case 29, 30:
		v.twist.Set((float64(value) - 64) / 24)
	case 49, 50:
		v.hue.Set(360 * unit)
	case 77, 78:
		v.warp.Set(0.35 * unit)
	case 79:
		s.mix.Set(unit)
	case 80:
		s.light.Set(unit * unit)
	}
}
