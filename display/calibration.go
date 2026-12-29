package display

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

// Calibration describes the device, independently of the artwork. Triples
// are RGB, and strips run left to right in logical display coordinates.
type Calibration struct {
	Version    int           `json:"version"`
	Brightness float64       `json:"brightness"`
	Gain       [3]float64    `json:"rgb_gain"`
	Saturation float64       `json:"saturation"`
	Gamma      float64       `json:"gamma"`
	Strips     [8][3]float64 `json:"strip_rgb_gain"`
}

func Neutral() Calibration {
	c := Calibration{Version: 1, Brightness: 1, Gain: [3]float64{1, 1, 1}, Saturation: 1, Gamma: 1}
	for i := range c.Strips {
		c.Strips[i] = c.Gain
	}
	return c
}

func (c Calibration) validate() error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported calibration version %d", c.Version)
	}
	if !(0 <= c.Brightness && c.Brightness <= 1 && 0 <= c.Saturation && c.Saturation <= 2 &&
		0.5 <= c.Gamma && c.Gamma <= 2) {
		return fmt.Errorf("invalid brightness, saturation or gamma")
	}
	for channel, gain := range c.Gain {
		if !(0.5 <= gain && gain <= 1.5) {
			return fmt.Errorf("invalid %c gain: %g", "RGB"[channel], gain)
		}
		for i, strip := range c.Strips {
			if !(0.75 <= strip[channel] && strip[channel] <= 1.25) {
				return fmt.Errorf("invalid strip %d %c gain: %g", i+1, "RGB"[channel], strip[channel])
			}
		}
	}
	return nil
}

func LoadCalibration(path string) (Calibration, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Calibration{}, err
	}
	// Decode arrays as slices first: encoding/json silently truncates
	// oversized arrays, which could apply a different panel's settings.
	var input struct {
		Calibration
		Gain   []float64   `json:"rgb_gain"`
		Strips [][]float64 `json:"strip_rgb_gain"`
	}
	input.Brightness, input.Saturation = math.NaN(), math.NaN()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		return Calibration{}, fmt.Errorf("read %s: %w", path, err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return Calibration{}, fmt.Errorf("unexpected data after calibration in %s", path)
	}
	c := input.Calibration
	if len(input.Gain) != len(c.Gain) || len(input.Strips) != len(c.Strips) {
		return Calibration{}, fmt.Errorf("%s: expected three RGB gains and eight strips", path)
	}
	copy(c.Gain[:], input.Gain)
	for i, strip := range input.Strips {
		if len(strip) != 3 {
			return Calibration{}, fmt.Errorf("%s: expected three RGB gains for strip %d", path, i+1)
		}
		copy(c.Strips[i][:], strip)
	}
	if err := c.validate(); err != nil {
		return Calibration{}, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Save replaces the previous calibration only after a complete write.
func (c Calibration) Save(path string) (err error) {
	if err := c.validate(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".calibration-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(f.Name()))
		}
	}()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err = enc.Encode(c); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

type correction struct {
	Calibration
	scale [8][3]float64
	curve [512]float64
}

// SetCalibration applies to subsequent uploads, leaving the source frame
// intact. Neutral settings bypass the transform entirely.
func (d *Display) SetCalibration(c Calibration) error {
	if err := c.validate(); err != nil {
		return err
	}
	if c == Neutral() {
		d.correction = nil
		return nil
	}
	if d.correction == nil {
		d.correction = &correction{}
	}
	t := d.correction
	if t.Calibration == c {
		return nil
	}
	if c.Gamma != t.Gamma && c.Gamma != 1 {
		// Keep every code in the darkest byte, then interpolate between
		// high-byte boundaries. No pow calls in the pixel loop.
		for i := 0; i < 256; i++ {
			t.curve[i] = 65535 * math.Pow(float64(i)/65535, c.Gamma)
			t.curve[256+i] = 65535 * math.Pow(float64((i+1)*256)/65535, c.Gamma)
		}
	}
	for x, strip := range c.Strips {
		for ch, gain := range strip {
			t.scale[x][ch] = c.Brightness * c.Gain[ch] * gain
		}
	}
	t.Calibration = c
	return nil
}

func (c *correction) channel(v, scale float64) uint16 {
	v = min(65535, max(0, v))
	if c.Gamma != 1 {
		i := int(v)
		f := v - float64(i)
		if i >= 256 {
			i = 255 + (i >> 8)
			f = v/256 - float64(i-255)
		}
		v = c.curve[i] + f*(c.curve[i+1]-c.curve[i])
	}
	return uint16(min(65535, v*scale+0.5))
}

func (c *correction) pixel(x int, p RGB) RGB {
	r, g, b := float64(p.R), float64(p.G), float64(p.B)
	if c.Saturation != 1 {
		y := 0.2126*r + 0.7152*g + 0.0722*b
		r = y + (r-y)*c.Saturation
		g = y + (g-y)*c.Saturation
		b = y + (b-y)*c.Saturation
	}
	s := &c.scale[x/8]
	return RGB{c.channel(r, s[0]), c.channel(g, s[1]), c.channel(b, s[2])}
}
