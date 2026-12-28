// Package graphics draws procedural artwork in linear light.
package graphics

import (
	"math"

	"github.com/lucasb-eyer/go-colorful"
)

type RGB struct{ R, G, B float64 }

func (c RGB) Mix(other RGB, t float64) RGB {
	return RGB{
		c.R + t*(other.R-c.R),
		c.G + t*(other.G-c.G),
		c.B + t*(other.B-c.B),
	}
}

const paletteSize = 128

type sample struct {
	angle, radius, ripple float64
}

// Spiral winds a repeating ribbon around a center. Phase, Twist (per
// radius) and Warp (ripple amplitude) are measured in turns.
type Spiral struct {
	Phase, Twist, Warp float64
	size               int
	points             [][4]sample
	palette            [paletteSize + 1]RGB
}

// NewSpiral uses coordinates from -1 to 1 on both axes. Cache the polar
// geometry of four subpixel samples per pixel for the life of the scene.
func NewSpiral(size, arms int, cx, cy float64) *Spiral {
	s := &Spiral{size: size, points: make([][4]sample, size*size)}
	for i := range s.points {
		for j := range s.points[i] {
			x := (2*float64(i%size)+float64(j%2)+0.5)/float64(size) - 1 - cx
			y := (2*float64(i/size)+float64(j/2)+0.5)/float64(size) - 1 - cy
			a := math.Atan2(y, x)
			r := math.Hypot(x, y)
			s.points[i][j] = sample{
				angle:  float64(arms) * a / (2 * math.Pi),
				radius: r,
				ripple: r * math.Sin(3*a+4*r),
			}
		}
	}
	return s
}

// SetHue builds one smooth cycle in Okhsl, then converts it to linear
// RGB before interpolation, spatial averaging and blending.
func (s *Spiral) SetHue(degrees float64) {
	for i := 0; i < paletteSize; i++ {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / paletteSize)
		c := colorful.Okhsl(degrees+55*sin, 0.92, 0.36+0.34*cos)
		r, g, b := c.Clamped().LinearRgb()
		s.palette[i] = RGB{r, g, b}
	}
	s.palette[paletteSize] = s.palette[0]
}

func (s *Spiral) At(x, y int) RGB {
	var sum RGB
	for _, p := range s.points[y*s.size+x] {
		u := (p.angle + s.Phase + s.Twist*p.radius + s.Warp*p.ripple) * paletteSize
		whole := math.Floor(u)
		i := int(whole) & (paletteSize - 1) // Wrap negative turns too.
		c := s.palette[i].Mix(s.palette[i+1], u-whole)
		sum.R += c.R
		sum.G += c.G
		sum.B += c.B
	}
	return RGB{sum.R / 4, sum.G / 4, sum.B / 4}
}
