package studio

import "math"

// 对插画中与眼线、唇线、发丝完全分离的小深色笔画，检查原始对比度。
// 只有被皮肤包围且原画确实存在暗芯时才保留；亮斑、红晕和照片纹理不放大。
func (p *painter) retainMarks(m *portraitMap, j int, src []uint32, book swatchBook) {
	r := m.people[j]
	if r.photo || r.w*p.mm < 12 {
		return
	}
	id := byte((j + 1) << 3)
	w := p.w
	box := r.bounds
	seen := make([]bool, box.Dx()*box.Dy())
	offset := func(i int) int { return (i/w-box.Min.Y)*box.Dx() + i%w - box.Min.X }
	var q []int
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			i := y*w + x
			if m.labels[i] != id|protectedFeature || seen[offset(i)] {
				continue
			}
			seen[offset(i)] = true
			q = append(q[:0], i)
			isolated := true
			var sx, sy, weight float64
			var darkest Vec
			darkest[0] = 100
			core := 0
			for n := 0; n < len(q); n++ {
				a := q[n]
				u, v := a%w, a/w
				if u <= box.Min.X || u >= box.Max.X-1 || v <= box.Min.Y || v >= box.Max.Y-1 {
					isolated = false
					continue
				}
				if math.Abs((float64(u)-r.x)/r.w) > .44 || float64(v) < r.y-.12*r.h || float64(v) > r.y+.32*r.h || p.inks[p.colors[a]].zone != 1 {
					isolated = false
				}
				c := lab(src[a])
				dl := r.skin[0] - c[0]
				if dl > 22 {
					core++
					wt := dl - 22
					weight += wt
					sx += wt * float64(u)
					sy += wt * float64(v)
					if c[0] < darkest[0] {
						darkest = c
					}
				}
				for _, d := range [8]int{-1, 1, -w, w, -w - 1, -w + 1, w - 1, w + 1} {
					b := a + d
					switch m.labels[b] {
					case id | protectedFeature:
						if !seen[offset(b)] {
							seen[offset(b)] = true
							q = append(q, b)
						}
					case id | faceSkin, id | faceCheek:
					default:
						isolated = false
					}
				}
			}
			if !isolated || core < 3 || float64(core)*p.mm*p.mm > .47 || float64(len(q))*p.mm*p.mm > 1.15 || r.skin[0]-darkest[0] < 38 {
				continue
			}
			cx, cy := sx/weight, sy/weight
			// 鼻尖的细阴影与被头发遮挡的小嘴不做圆点扩张。
			if math.Abs(cx-r.x) < .16*r.w {
				continue
			}
			radius := max(.34/p.mm, math.Sqrt(float64(core)/math.Pi))
			safe := true
			for _, a := range q {
				if math.Hypot(float64(a%w)-cx, float64(a/w)-cy) > radius*1.8 {
					safe = false
					break
				}
			}
			target := darkest
			target[0] = max(33, darkest[0])
			shade, _ := p.portraitInk(target, book.paint)
			if !safe || shade == 0 || p.inks[shade].lab[0] > r.skin[0]-20 {
				continue
			}
			start := len(q)
			for v := int(math.Max(0, cy-radius)); v <= int(cy+radius) && v < p.h; v++ {
				for u := int(math.Max(0, cx-radius)); u <= int(cx+radius) && u < w; u++ {
					if math.Hypot(float64(u)-cx, float64(v)-cy) > radius {
						continue
					}
					a := v*w + u
					k := m.labels[a]
					if (k != id|faceSkin && k != id|faceCheek && k != id|protectedFeature) || p.inks[p.colors[a]].zone != 1 {
						safe = false
					}
					q = append(q, a)
				}
			}
			if !safe {
				continue
			}
			// 只覆盖暗芯和最小可印圆面，外圈过渡色交给后续边界整理。
			for _, a := range q[start:] {
				m.labels[a] = id | faceMark
				if p.colors[a] != shade {
					p.colors[a] = shade
					p.stats.Recolored++
				}
			}
		}
	}
}
