package demo

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
)

const side = 320

// palettes have a background, and three colours for the shapes.
var palettes = [][4]color.RGBA{
	{{0x14, 0x21, 0x3d, 255}, {0xfc, 0xa3, 0x11, 255}, {0xe5, 0xe5, 0xe5, 255}, {0x3a, 0x6e, 0xa5, 255}},
	{{0x26, 0x46, 0x53, 255}, {0x2a, 0x9d, 0x8f, 255}, {0xe9, 0xc4, 0x6a, 255}, {0xe7, 0x6f, 0x51, 255}},
	{{0xf1, 0xe3, 0xd3, 255}, {0xd9, 0x4f, 0x30, 255}, {0x2d, 0x30, 0x47, 255}, {0x8f, 0xb3, 0x9a, 255}},
	{{0x2b, 0x1b, 0x3d, 255}, {0xff, 0x6b, 0x9d, 255}, {0xc4, 0x9b, 0xff, 255}, {0xff, 0xd1, 0x66, 255}},
	{{0x0b, 0x3c, 0x49, 255}, {0x73, 0x1d, 0xd8, 255}, {0x4c, 0xe0, 0xd2, 255}, {0xf7, 0xf7, 0xff, 255}},
	{{0x3d, 0x26, 0x1b, 255}, {0xc9, 0x6f, 0x3b, 255}, {0xf0, 0xd9, 0xa8, 255}, {0x7a, 0x8b, 0x5c, 255}},
}

// cover draws an album's cover. It is always the same for the same ID.
func cover(id string) []byte {
	h := fnv.New64a()
	_, _ = h.Write([]byte(id))
	r := rand.New(rand.NewPCG(h.Sum64(), 1))
	p := palettes[r.IntN(len(palettes))]
	at := [...]func(x, y float64) color.RGBA{sunset(p, r), rings(p, r), tiles(p, r), hills(p, r)}[r.IntN(4)]
	if id == "lanterns" { // the one in most pictures
		at = sunset(palettes[0], r)
	}
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			var sum [3]int
			for i := range 4 { // smooth edges
				c := at((float64(x)+float64(i%2)/2+0.25)/side, (float64(y)+float64(i/2)/2+0.25)/side)
				sum[0], sum[1], sum[2] = sum[0]+int(c.R), sum[1]+int(c.G), sum[2]+int(c.B)
			}
			img.SetRGBA(x, y, color.RGBA{uint8(sum[0] / 4), uint8(sum[1] / 4), uint8(sum[2] / 4), 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// sunset is a sun above water that breaks its reflection into strips.
func sunset(p [4]color.RGBA, _ *rand.Rand) func(x, y float64) color.RGBA {
	return func(x, y float64) color.RGBA {
		d := math.Hypot(x-0.5, y-0.42)
		switch {
		case y < 0.62 && d < 0.24:
			return p[1]
		case y < 0.62:
			return p[0]
		case int(y*26)%2 == 0 && math.Abs(x-0.5) < 0.30-(y-0.62)*0.45:
			return p[1]
		case int(y*26)%2 == 0 && math.Abs(x-0.5) < 0.46-(y-0.62)*0.2:
			return p[2]
		}
		return p[3]
	}
}

// rings are circles around a point that isn't the middle.
func rings(p [4]color.RGBA, r *rand.Rand) func(x, y float64) color.RGBA {
	cx, cy := 0.25+r.Float64()/2, 0.25+r.Float64()/2
	return func(x, y float64) color.RGBA {
		d := math.Hypot(x-cx, y-cy)
		if d > 0.52 {
			return p[0]
		}
		return p[int(d*14)%4]
	}
}

// tiles are quarter circles in a grid.
func tiles(p [4]color.RGBA, r *rand.Rand) func(x, y float64) color.RGBA {
	const n = 4
	var turn, fill [n * n]int
	for i := range turn {
		turn[i], fill[i] = r.IntN(4), 1+r.IntN(3)
	}
	return func(x, y float64) color.RGBA {
		i, j := min(int(x*n), n-1), min(int(y*n), n-1)
		u, v := x*n-float64(i), y*n-float64(j)
		k := j*n + i
		if turn[k]&1 == 1 {
			u = 1 - u
		}
		if turn[k]&2 == 2 {
			v = 1 - v
		}
		if math.Hypot(u, v) < 0.96 {
			return p[fill[k]]
		}
		return p[0]
	}
}

// hills are waves, one before the other.
func hills(p [4]color.RGBA, r *rand.Rand) func(x, y float64) color.RGBA {
	var phase [3]float64
	for i := range phase {
		phase[i] = r.Float64() * 6
	}
	return func(x, y float64) color.RGBA {
		for i := 2; i >= 0; i-- {
			if y > 0.42+0.18*float64(i)+0.07*math.Sin(x*(5+2*float64(i))+phase[i]) {
				return p[i+1]
			}
		}
		if math.Hypot(x-0.72, y-0.22) < 0.1 {
			return p[2]
		}
		return p[0]
	}
}
