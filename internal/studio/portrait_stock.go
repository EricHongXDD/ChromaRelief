package studio

import (
	"context"
	"math"
)

// 库存配色在实际使用的采样网格上识别；透明留空和独立材料不进入改色队列。
type portraitRaster struct {
	width int
	rgb   []uint32
}
type stockPortrait struct {
	EvenSkin, CleanHair bool
	Excluded            uint32
}

func (f Frame) targetLab(n int) Vec {
	if i := n - f.start; i >= 0 && i < len(f.adjusted) {
		return f.adjusted[i]
	}
	return f.Tones[n].Lab
}

func (r *portraitRaster) apply(ctx context.Context, f *Frame, o Options, s stockPortrait) (*portraitPreview, error) {
	m, e := findPortraits(ctx, r.rgb, r.width, len(r.rgb)/r.width)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if e != nil {
		return &portraitPreview{Warning: e.Error()}, nil
	}
	if len(m.people) > 0 {
		if e = m.refineStock(ctx, f, o, s); e != nil {
			return nil, e
		}
	}
	return m.view()
}

// 分开记录原图色和目标色。同一原色在脸上、衣服和独立装饰上可以落到不同配方。
// 排名、热力图、取色读数仍然度量打印配方相对原图的误差。
func (m *portraitMap) refineStock(ctx context.Context, f *Frame, o Options, s stockPortrait) error {
	m.excluded = s.Excluded
	for i, n := range f.Pixels {
		if n < 0 || o.Accent != nil && o.Mask[i] != 0 {
			m.labels[i] = 0
		}
	}
	type match struct {
		src int
		dst Vec
	}
	seen := make(map[match]int)
	f.start = len(f.Tones)
	for i, code := range m.labels {
		if i%8192 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		if code == 0 || s.Excluded&(1<<((code>>3)-1)) != 0 {
			continue
		}
		j := int(code>>3) - 1
		n := f.Pixels[i]
		q := f.Tones[n].Lab
		var dst Vec
		switch code & roleBits {
		case faceSkin, faceCheek:
			if !s.EvenSkin {
				continue
			}
			r := &m.people[j]
			dst = r.skin
			if r.photo {
				dst[0] += (q[0] - dst[0]) * .86
				for k := 1; k < 3; k++ {
					dst[k] += (q[k] - dst[k]) * .36
				}
			}
			if math.Abs(dst[0]-q[0]) > 18 {
				continue
			}
		case headHair:
			if !s.CleanHair {
				continue
			}
			dst = m.localHair(i, f, o)
		default:
			continue
		}
		if dst == q {
			continue
		}
		key := match{n, dst}
		id, ok := seen[key]
		if !ok {
			id = len(f.Tones)
			seen[key] = id
			f.Tones = append(f.Tones, Tone{Lab: q})
			f.adjusted = append(f.adjusted, dst)
		}
		f.Pixels[i] = id
		f.Tones[n].Count--
		f.Tones[id].Count++
	}
	return ctx.Err()
}

// 两侧都有同色邻居时保护贯穿像素的细线。只有周围高度、分区、人物均相同，
// 且邻居高度一致地指向另一种颜色时才替换孤立斑点。平坦区域对相近色做轻度收敛。
func (m *portraitMap) localHair(i int, f *Frame, o Options) Vec {
	q := f.Tones[f.Pixels[i]].Lab
	w := m.w
	var around [8]Vec
	var near [8]bool
	var sum Vec
	n, k := 0, 0
	for dir, d := range [8]int{1, -1, w, -w, w + 1, -w - 1, w - 1, -w + 1} {
		a := i + d
		if a < 0 || a >= len(m.labels) || m.labels[a] != m.labels[i] || a%w-i%w > 1 || i%w-a%w > 1 {
			continue
		}
		if len(o.Tops) > 0 && (o.Tops[a] != o.Tops[i] || o.Zones[a] != o.Zones[i]) {
			continue
		}
		v := f.Tones[f.Pixels[a]].Lab
		around[n] = v
		n++
		if sqDist(q, v) < 64 {
			near[dir] = true
			k++
			for c := range sum {
				sum[c] += v[c]
			}
		}
	}
	if n < 5 {
		return q
	}
	if k < 4 {
		for a := 0; a < 8; a += 2 {
			if near[a] && near[a+1] {
				return q
			}
		}
		if k > 1 || n < 6 {
			return q
		}
		// 以邻域中真实存在的颜色为中心，避免跨两束头发凭空混出第三种颜色。
		best, ct := q, 0
		for _, candidate := range around[:n] {
			score := 0
			for _, v := range around[:n] {
				if sqDist(v, candidate) < 81 {
					score++
				}
			}
			if score > ct {
				best, ct = candidate, score
			}
		}
		if ct*4 >= n*3 && math.Abs(best[0]-q[0]) < 28 {
			return best
		}
		return q
	}
	if k*4 < n*3 {
		return q
	}
	for ch := range q {
		step := 2.
		if ch > 0 {
			step = 3
		}
		mean := (sum[ch] + 2*q[ch]) / float64(k+2)
		q[ch] = math.Round(mean/step) * step
	}
	return q
}
