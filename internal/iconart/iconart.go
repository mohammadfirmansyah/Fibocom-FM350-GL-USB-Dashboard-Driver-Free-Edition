// Package iconart draws the application icon and the status icons of the
// tray (signal bars) with anti-aliasing, using only the standard library.
package iconart

import (
	"image"
	"image/color"
	"math"
)

// shape reports the coverage (0..1) of a point.
type shape func(x, y float64) bool

// roundRect returns a rounded rectangle membership test.
func roundRect(x0, y0, x1, y1, r float64) shape {
	return func(x, y float64) bool {
		if x < x0 || x > x1 || y < y0 || y > y1 {
			return false
		}
		cx := math.Max(x0+r, math.Min(x, x1-r))
		cy := math.Max(y0+r, math.Min(y, y1-r))
		dx, dy := x-cx, y-cy
		return dx*dx+dy*dy <= r*r
	}
}

func circle(cx, cy, r float64) shape {
	return func(x, y float64) bool {
		dx, dy := x-cx, y-cy
		return dx*dx+dy*dy <= r*r
	}
}

// layer is a shape with a paint function (color at a point).
type layer struct {
	s     shape
	paint func(x, y float64) color.NRGBA
}

func solid(c color.NRGBA) func(x, y float64) color.NRGBA {
	return func(float64, float64) color.NRGBA { return c }
}

// render rasterizes layers (back to front) with ss×ss supersampling.
func render(size int, layers []layer) *image.NRGBA {
	const ss = 4
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64 // premultiplied accumulation
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := float64(px) + (float64(sx)+0.5)/ss
					y := float64(py) + (float64(sy)+0.5)/ss
					var cr, cg, cb, ca float64
					for _, l := range layers {
						if !l.s(x, y) {
							continue
						}
						c := l.paint(x, y)
						al := float64(c.A) / 255
						cr = float64(c.R)/255*al + cr*(1-al)
						cg = float64(c.G)/255*al + cg*(1-al)
						cb = float64(c.B)/255*al + cb*(1-al)
						ca = al + ca*(1-al)
					}
					r, g, b, a = r+cr, g+cg, b+cb, a+ca
				}
			}
			n := float64(ss * ss)
			r, g, b, a = r/n, g/n, b/n, a/n
			if a <= 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{R: u8(r / a), G: u8(g / a), B: u8(b / a), A: u8(a)})
		}
	}
	return img
}

func u8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(v*255 + 0.5)
}

func lerp(a, b color.NRGBA, t float64) color.NRGBA {
	t = math.Max(0, math.Min(1, t))
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return color.NRGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), m(a.A, b.A)}
}

// bars returns four signal bars inside the box (x0,y0)-(x1,y1).
func bars(x0, y0, x1, y1 float64) [4]shape {
	w := x1 - x0
	gap := w * 0.09
	bw := (w - 3*gap) / 4
	var out [4]shape
	for i := 0; i < 4; i++ {
		h := (y1 - y0) * (0.34 + 0.22*float64(i))
		bx := x0 + float64(i)*(bw+gap)
		out[i] = roundRect(bx, y1-h, bx+bw, y1, bw*0.28)
	}
	return out
}

// AppIcon draws the application icon: signal bars on a rounded gradient tile.
func AppIcon(size int) *image.NRGBA {
	s := float64(size)
	top := color.NRGBA{0x0E, 0xA5, 0xA0, 0xFF}    // teal
	bottom := color.NRGBA{0x25, 0x4F, 0xD8, 0xFF} // blue
	m := s * 0.04
	tile := layer{roundRect(m, m, s-m, s-m, s*0.22), func(x, y float64) color.NRGBA { return lerp(top, bottom, (x*0.35+y)/(s*1.35)) }}
	ls := []layer{tile}
	white := color.NRGBA{255, 255, 255, 255}
	for _, b := range bars(s*0.19, s*0.27, s*0.64, s*0.77) {
		ls = append(ls, layer{b, solid(white)})
	}
	// "AI" spark: a small bright dot with a soft ring at the top right
	ls = append(ls,
		layer{circle(s*0.775, s*0.265, s*0.085), solid(color.NRGBA{255, 255, 255, 64})},
		layer{circle(s*0.775, s*0.265, s*0.052), solid(color.NRGBA{0xFD, 0xE0, 0x47, 0xFF})})
	return render(size, ls)
}

// Tray icon states.
const (
	StateOK      = "ok"      // connected
	StateBusy    = "busy"    // connecting / recovering / maintenance
	StateIdle    = "idle"    // disconnected
	StateError   = "error"   // no modem / SIM problem / blocked
	StateOffline = "offline" // service not reachable
)

var stateColor = map[string]color.NRGBA{
	StateOK:      {0x16, 0xA3, 0x4A, 0xFF},
	StateBusy:    {0xF5, 0x9E, 0x0B, 0xFF},
	StateIdle:    {0x8A, 0x94, 0xA6, 0xFF},
	StateError:   {0xE1, 0x1D, 0x48, 0xFF},
	StateOffline: {0x8A, 0x94, 0xA6, 0xFF},
}

// TrayIcon draws the status icon: filled bars show the signal (0-4), the
// color shows the connection state; badge adds a blue dot (unread SMS).
func TrayIcon(size int, state string, level int, badge bool) *image.NRGBA {
	s := float64(size)
	on, ok := stateColor[state]
	if !ok {
		on = stateColor[StateIdle]
	}
	off := color.NRGBA{0x9C, 0xA3, 0xAF, 0x70}
	if state == StateOffline || state == StateError {
		level = 0
	}
	if state == StateIdle && level == 0 {
		level = 0
	}
	var ls []layer
	pad := s * 0.06
	for i, b := range bars(pad, s*0.12, s-pad, s-pad) {
		c := off
		if i < level {
			c = on
		}
		ls = append(ls, layer{b, solid(c)})
	}
	switch state {
	case StateError, StateOffline:
		// a small cross badge at the top left
		cx, cy, r := s*0.24, s*0.26, s*0.2
		ls = append(ls, layer{circle(cx, cy, r), solid(on)})
		w := r * 0.32
		cross := func(x, y float64) bool {
			dx, dy := x-cx, y-cy
			return (math.Abs(dx-dy) < w || math.Abs(dx+dy) < w) && dx*dx+dy*dy < (r*0.62)*(r*0.62)
		}
		ls = append(ls, layer{cross, solid(color.NRGBA{255, 255, 255, 255})})
	case StateBusy:
		ls = append(ls, layer{circle(s*0.22, s*0.24, s*0.15), solid(on)})
	}
	if badge {
		ls = append(ls, layer{circle(s*0.80, s*0.22, s*0.17), solid(color.NRGBA{0x25, 0x63, 0xEB, 0xFF})})
	}
	return render(size, ls)
}
