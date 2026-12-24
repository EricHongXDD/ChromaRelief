package studio

import (
	"bytes"
	"errors"
	"image"
	"math"
	"slices"
)

type CardPoint struct{ X, Y float64 }
type cardProjection func(float64, float64) CardPoint
type cardPhoto struct {
	w, h   int
	pixels []uint32
}

func readCardPhoto(data []byte) (cardPhoto, error) {
	if _, err := CheckImage(data); err != nil {
		return cardPhoto{}, err
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return cardPhoto{}, err
	}
	w, h := im.Bounds().Dx(), im.Bounds().Dy()
	if min(w, h) < 240 || max(w, h) > 2048 {
		return cardPhoto{}, errors.New("需要清晰的完整色卡照片（240～2048 像素）")
	}
	p := cardPhoto{w, h, make([]uint32, w*h)}
	for i := range p.pixels {
		r, g, b, _ := im.At(i%w, i/w).RGBA()
		p.pixels[i] = (r>>8)<<16 | (g>>8)<<8 | b>>8
	}
	return p, nil
}

func (p cardPhoto) at(q CardPoint) uint32 {
	x, y := int(q.X), int(q.Y)
	return p.pixels[min(max(y, 0), p.h-1)*p.w+min(max(x, 0), p.w-1)]
}

func lightness8(c uint32) int { return int((54*(c>>16) + 183*(c>>8&255) + 19*(c&255)) >> 8) }

// 黑色连通域筛出实心方块，最终由几何比例及七位校验码排除深色样块。
func (p cardPhoto) markers(threshold int) []CardPoint {
	type marker struct {
		center CardPoint
		size   int
	}
	var list []marker
	mask := make([]bool, len(p.pixels))
	for i, c := range p.pixels {
		mask[i] = lightness8(c) < threshold
	}
	q := make([]int, 0, 512)
	for i := range mask {
		if !mask[i] {
			continue
		}
		q = append(q[:0], i)
		mask[i] = false
		x0, y0, x1, y1 := p.w, p.h, 0, 0
		var sx, sy float64
		for j := 0; j < len(q); j++ {
			k := q[j]
			x, y := k%p.w, k/p.w
			sx += float64(x)
			sy += float64(y)
			x0, x1 = min(x, x0), max(x, x1)
			y0, y1 = min(y, y0), max(y, y1)
			for _, n := range [...]int{k - 1, k + 1, k - p.w, k + p.w} {
				if n >= 0 && n < len(mask) && mask[n] && (n/p.w == y || n%p.w == x) {
					mask[n] = false
					q = append(q, n)
				}
			}
		}
		w, h := x1-x0+1, y1-y0+1
		if min(w, h) < 12 || max(w, h) > min(p.w, p.h)/5 || max(w, h) > 2*min(w, h) || len(q)*100 < 40*w*h {
			continue
		}
		center := CardPoint{sx/float64(len(q)) + .5, sy/float64(len(q)) + .5}
		if lightness8(p.at(center)) >= threshold {
			continue
		}
		list = append(list, marker{center, len(q)})
	}
	// 四点的面积应接近，边长约为定位块边长的十倍。
	slices.SortFunc(list, func(a, b marker) int { return b.size - a.size })
	list = list[:min(len(list), 160)]
	var candidates []CardPoint
	for i, a := range list {
		neighbors := 0
		for _, b := range list {
			if b.size*3 < a.size || b.size > 3*a.size {
				continue
			}
			d := math.Hypot(a.center.X-b.center.X, a.center.Y-b.center.Y) / math.Sqrt(float64(a.size))
			if d > 7 && d < 15 {
				neighbors++
			}
		}
		if neighbors >= 2 {
			candidates = append(candidates, list[i].center)
		}
		if len(candidates) >= 48 {
			break
		}
	}
	return candidates
}

// 单位正方形到四个定位块中心的透视映射，坐标以卡片毫米数表示。
func projection(c []CardPoint) cardProjection {
	a, b, d, e := c[0], c[1], c[2], c[3]
	u, v, w, t := b.X-d.X, e.X-d.X, b.Y-d.Y, e.Y-d.Y
	dx, dy := a.X-b.X+d.X-e.X, a.Y-b.Y+d.Y-e.Y
	g, h := (dx*t-v*dy)/(u*t-v*w), (u*dy-dx*w)/(u*t-v*w)
	return func(x, y float64) CardPoint {
		x, y = (x-7)/86, (y-7)/86
		den := 1 + g*x + h*y
		return CardPoint{(a.X + (b.X-a.X+g*b.X)*x + (e.X-a.X+h*e.X)*y) / den, (a.Y + (b.Y-a.Y+g*b.Y)*x + (e.Y-a.Y+h*e.Y)*y) / den}
	}
}

func (p cardPhoto) identify(c []CardPoint) int {
	for i, a := range c {
		b, d := c[(i+1)%4], c[(i+2)%4]
		if a.X < 0 || a.X >= float64(p.w) || a.Y < 0 || a.Y >= float64(p.h) {
			return -1
		}
		if (b.X-a.X)*(d.Y-b.Y)-(b.Y-a.Y)*(d.X-b.X) < 16000 {
			return -1
		}
	}
	f := projection(c)
	dark, white := 0, 0
	for _, a := range c {
		dark += lightness8(p.at(a))
	}
	for _, x := range []float64{20, 40, 60, 80} {
		white += lightness8(p.at(f(x, 93)))
	}
	if white-dark < 320 {
		return -1
	}
	cut := (dark + white) / 8
	var code int
	for i := 0; i < 7; i++ {
		x := float64(20 + i*10)
		if lightness8(p.at(f(x, 7))) < cut {
			code |= 1 << i
		}
		if lightness8(p.at(f(7, x))) < cut || lightness8(p.at(f(93, x))) < cut {
			return -1
		}
	}
	for card := 0; card < 7; card++ {
		expected := 0
		for i := 0; i < 7; i++ {
			if cardBit(card, i) {
				expected |= 1 << i
			}
		}
		if code == expected {
			return card
		}
	}
	return -1
}

func (p cardPhoto) locate(manual []CardPoint) (int, []CardPoint, error) {
	if len(manual) == 0 {
		for _, cut := range []int{90, 135, 60, 175} {
			pts := p.markers(cut)
			for _, a := range pts {
				for _, b := range pts {
					dx, dy := b.X-a.X, b.Y-a.Y
					side := math.Hypot(dx, dy)
					if side < 150 {
						continue
					}
					for _, e := range pts {
						if math.Hypot(e.X-a.X+dy, e.Y-a.Y-dx) > side*.36 {
							continue
						}
						for _, d := range pts {
							if math.Hypot(d.X-e.X-dx, d.Y-e.Y-dy) > side*.29 {
								continue
							}
							c := []CardPoint{a, b, d, e}
							if id := p.identify(c); id >= 0 {
								return id, c, nil
							}
						}
					}
				}
			}
		}
	} else if len(manual) == 4 {
		for i := 0; i < 4; i++ {
			if id := p.identify(manual); id >= 0 {
				return id, manual, nil
			}
			manual = append(manual[1:], manual[0])
		}
	}
	return -1, nil, errors.New("未识别校准卡，请拍全四角与编码，或顺时针点选四个黑方块中心")
}

// 在色块中心取中位数，避开台阶立面、边缘阴影和少量反光点。
func (p cardPhoto) sample(f cardProjection, x, y float64) Vec {
	var samples [3][81]int
	for i := 0; i < 81; i++ {
		rgb := p.at(f(x+float64(i%9-4)*.55, y+float64(i/9-4)*.55))
		for j := 0; j < 3; j++ {
			samples[j][i] = int(rgb >> (8 * (2 - j)) & 255)
		}
	}
	var v Vec
	for j := range samples {
		slices.Sort(samples[j][:])
		v[j] = linear(uint32(samples[j][40]))
	}
	return v
}

func (p cardPhoto) measure(c []CardPoint) ([36]Vec, error) {
	var samples [36]Vec
	f := projection(c)
	var refs [2][2]Vec
	lo, hi := Vec{1, 1, 1}, Vec{}
	for ix, x := range []float64{7, 93} {
		for iy, y := range []float64{7, 93} {
			b := p.sample(f, x, y)
			w := p.sample(f, x, 18+64*float64(iy))
			refs[ix][iy] = w
			for j := range w {
				if w[j] < .18 || w[j] > .985 || b[j] > w[j]*.26 {
					return samples, errors.New("白边过曝、欠曝或定位点对比不足，请用均匀散射光重拍")
				}
				lo[j], hi[j] = min(lo[j], w[j]), max(hi[j], w[j])
				if hi[j] > 1.45*lo[j] {
					return samples, errors.New("白边亮度不均，请避开阴影和反光")
				}
			}
		}
	}
	for i := range samples {
		x, y := float64(20+12*(i%6)), float64(20+12*(i/6))
		v := p.sample(f, x, y)
		// 在四处白边之间插值，补偿缓慢变化的光照。
		u, t := (x-7)/86, (y-18)/64
		for j := range v {
			top := (1-u)*refs[0][0][j] + u*refs[1][0][j]
			bottom := (1-u)*refs[0][1][j] + u*refs[1][1][j]
			samples[i][j] = min(1, v[j]/((1-t)*top+t*bottom))
		}
	}
	return samples, nil
}
