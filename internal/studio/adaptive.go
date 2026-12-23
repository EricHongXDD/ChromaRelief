package studio

import (
	"context"
	"math"
	"slices"
)

// 先在同一配方高度内合并相近的原图色，减少由相机噪声产生的孤岛。
// 对人物保留较多代表色，独立耗材和不同高度不会相互串色。
type paintGroup struct {
	window  band
	fixed   bool
	colors  []Tone
	samples []int
	limit   int
	edges   [][]int
}
type adaptiveFrame struct {
	width       int
	locked      []bool
	tops, zones []byte
	depth       int
	plan        schedule
	frame       Frame
	groups      []paintGroup
	target      []int
}

func prepareAdaptive(o Options, f Frame) *adaptiveFrame {
	a := &adaptiveFrame{width: o.width, tops: o.Tops, zones: o.Zones, locked: make([]bool, len(f.Pixels)), depth: o.Layers, plan: planLayers(o, f), frame: f, target: make([]int, len(f.Pixels))}
	type key struct {
		top   byte
		fixed bool
	}
	indices := make(map[key]int)
	for i, n := range f.Pixels {
		if n < 0 {
			continue
		}
		k := key{o.Tops[i], o.Accent != nil && o.Mask[i] != 0}
		a.locked[i] = k.fixed
		j, ok := indices[k]
		if !ok {
			j = len(a.groups)
			indices[k] = j
			a.groups = append(a.groups, paintGroup{window: a.plan.bands[k.top], fixed: k.fixed, limit: 10})
		}
		g := &a.groups[j]
		if o.Zones[i] == 1 {
			g.limit = 36
		}
		g.samples = append(g.samples, i)
	}
	base := 0
	for j := range a.groups {
		g := &a.groups[j]
		if g.fixed {
			g.limit = 1
		}
		g.cluster(a, base)
		g.adjacency(a, base)
		base += len(g.colors)
	}
	return a
}

func (g *paintGroup) cluster(a *adaptiveFrame, base int) {
	// 每次沿加权方差最大的方向切分同一色簇，以像素数为权重。
	f := a.frame
	type box struct {
		points []int
		mean   Vec
		axis   int
		score  float64
	}
	makeBox := func(p []int) box {
		b := box{points: p}
		var sum2 Vec
		for _, i := range p {
			for k, v := range f.targetLab(f.Pixels[i]) {
				b.mean[k] += v
				sum2[k] += v * v
			}
		}
		for k, v := range b.mean {
			b.mean[k] = v / float64(len(p))
			variance := sum2[k] - v*b.mean[k]
			if variance > b.score && variance > 4*float64(len(p)) {
				b.axis = k
				b.score = variance
			}
		}
		return b
	}
	boxes := []box{makeBox(g.samples)}
	for len(boxes) < g.limit {
		best := 0
		for k := range boxes {
			if boxes[k].score > boxes[best].score {
				best = k
			}
		}
		b := boxes[best]
		if b.score == 0 {
			break
		}
		l := 0
		for j, i := range b.points {
			if f.targetLab(f.Pixels[i])[b.axis] < b.mean[b.axis] {
				b.points[j], b.points[l] = b.points[l], b.points[j]
				l++
			}
		}
		if l == 0 || l == len(b.points) {
			boxes[best].score = 0
			continue
		}
		boxes[best] = makeBox(b.points[:l])
		boxes = append(boxes, makeBox(b.points[l:]))
	}
	slices.SortStableFunc(boxes, func(x, y box) int { return len(y.points) - len(x.points) })
	for j, b := range boxes {
		g.colors = append(g.colors, Tone{Lab: b.mean, Count: len(b.points)})
		for _, p := range b.points {
			a.target[p] = base + j
		}
	}
}

// 按真实层厚逐层传播。候选配方最多三段连续色，不限制连续色内的薄层数。
func compactPalette(ids []int, c [9]Coat, steps []int) []Point {
	thick := c
	for i, v := range c {
		for j, a := range v.A {
			thick[i].A[j] = math.Pow(a, 2.5)
		}
	}
	out := make([]Point, 0, 512)
	var visit func(Vec, int, int, int, uint64)
	visit = func(prev Vec, j, last, runs int, code uint64) {
		if j == len(steps) {
			rgb := srgb(prev)
			out = append(out, Point{Lab: lab(rgb), RGB: rgb, Code: code})
			return
		}
		for _, id := range ids {
			count := runs
			if id != last {
				count++
			}
			if count > 3 {
				continue
			}
			v := c[id]
			if steps[j] == 20 {
				v = thick[id]
			}
			visit(v.layer(prev), j+1, id, count, code<<4|uint64(id))
		}
	}
	visit(Vec{1, 1, 1}, 0, -1, 0, 0)
	return out
}

func (a *adaptiveFrame) evaluate(ctx context.Context, ids []int, c [9]Coat, accent *int, render bool) (Rank, []byte) {
	r := Rank{IDs: ids}
	mix := ids
	if accent != nil {
		mix = ids[:6]
	}
	used := make([]uint16, len(a.plan.steps))
	for _, g := range a.groups {
		for j := 0; j < g.window.start; j++ {
			used[j] |= 1 << 1
		}
		if g.fixed {
			for j := g.window.start; j < g.window.end; j++ {
				used[j] |= 1 << *accent
			}
		}
	}
	var chosen []Point

	cache := map[string][]Point{}
	for _, g := range a.groups {
		if ctx.Err() != nil {
			return r, nil
		}
		w := g.window
		steps := a.plan.steps[w.start:w.end]
		if g.fixed {
			pt := Point{RGB: silkRGB}
			if *accent != goldID {
				pt = compactPalette([]int{*accent}, c, steps)[0]
			} else {
				for range steps {
					pt.Code = pt.Code<<4 | goldID
				}
				pt.Lab = lab(pt.RGB)
			}
			chosen = append(chosen, pt)

			continue
		}
		key := ""
		for _, h := range steps {
			key += string(rune(h))
		}
		pts, ok := cache[key]
		if !ok {
			pts = compactPalette(mix, c, steps)
			cache[key] = pts
		}
		base := len(chosen)
		for jTone, tone := range g.colors {
			best := math.Inf(1)
			var hit Point
			for j := range pts {
				p := &pts[j]
				d := math.Sqrt(sqDist(p.Lab, tone.Lab))
				if d >= best {
					continue
				}
				code := p.Code
				for k := w.end - 1; k >= w.start; k-- {
					if used[k]&(1<<(code&15)) == 0 {
						d += .6
					}
					code >>= 4
				}
				if d < best {
					best = d
					hit = *p
				}
			}
			hit = g.reduceEdges(jTone, chosen[base:], pts, used, hit)
			code := hit.Code
			for k := w.end - 1; k >= w.start; k-- {
				used[k] |= 1 << (code & 15)
				code >>= 4
			}
			chosen = append(chosen, hit)

		}
	}
	assign := a.coalesce(chosen)
	unique := map[uint32]bool{}
	f := a.frame
	size := 5 + codeBytes(a.depth)
	var buf []byte
	if render {
		buf = make([]byte, len(f.Pixels)*size)
	}
	// 评分始终与每一个原始像素比较，包含配方压缩带来的误差。
	for i, n := range f.Pixels {
		if n < 0 {
			continue
		}
		b := &chosen[assign[i]]
		unique[b.RGB] = true
		de := math.Sqrt(sqDist(b.Lab, f.Tones[n].Lab))
		r.Mean += de
		r.Max = max(r.Max, de)
		if de <= 5 {
			r.Within++
		}
		if render {
			putHit(buf[i*size:(i+1)*size], Hit{b.RGB, b.Code, de})
		}
	}
	r.Colors = len(unique)
	r.Mean /= float64(f.Count)
	r.Within *= 100 / float64(f.Count)
	return r, buf
}

func putHit(row []byte, h Hit) {
	delta := int(math.Round(h.Delta * 100))
	row[0], row[1], row[2] = byte(h.RGB>>16), byte(h.RGB>>8), byte(h.RGB)
	for j := len(row) - 3; j >= 3; j-- {
		row[j] = byte(h.Code)
		h.Code >>= 8
	}
	row[len(row)-2], row[len(row)-1] = byte(delta>>8), byte(delta)
}
