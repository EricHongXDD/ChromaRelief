package studio

import "math"

// 同样可选的近似色，优先沿用相邻区域已经有的铺料组合。每一层颜色不同就会
// 多出一条切片边界，因此用实际分歧层数计代价。眼口和独立装饰保持原样。
func (p *painter) harmonize(strength float64) {
	n := len(p.inks)
	loss := make([]float64, n*n)
	seam := make([]float64, n*n)
	for i, c := range p.inks {
		if c.zone != 1 {
			continue
		}
		for j, d := range p.inks {
			if d.zone != 1 || i == j {
				continue
			}
			dl := c.lab[0] - d.lab[0]
			loss[i*n+j] = sqDist(c.lab, d.lab) + dl*dl*.82
			if p.refined {
				loss[i*n+j] = 2.4 * printCost(c.lab, d.lab, math.Inf(1))
			}
			diff := 0
			for k := 0; k < min(len(c.colors), len(d.colors)); k++ {
				if c.colors[k] != d.colors[k] {
					diff++
				}
			}
			seam[i*n+j] = (10. + 6.*float64(diff)) * math.Min(2., .1066667/p.mm) * strength
		}
	}
	a := p.colors
	w := p.w
	start := append([]int(nil), a...)
	for pass := 0; pass < 4; pass++ {
		changed := 0
		for k := w + 1; k < len(a)-w-1; k++ {
			i := k
			if pass%2 == 1 {
				i = len(a) - 1 - k
			}
			if i%w == 0 || i%w == w-1 {
				continue
			}
			v := a[i]
			if v == a[i-1] && v == a[i+1] && v == a[i-w] && v == a[i+w] || p.inks[v].zone != 1 || p.special[i] != 0 && (!p.refined || p.special[i] == 2) {
				continue
			}
			old := start[i]
			near := [8]int{a[i-1], a[i+1], a[i-w], a[i+w], a[i-w-1], a[i-w+1], a[i+w-1], a[i+w+1]}
			score := func(id int) float64 {
				s := loss[old*n+id]
				if p.special[i] != 0 {
					s *= 2.8
				}
				row := seam[id*n : (id+1)*n]
				for q, u := range near {
					if q < 4 {
						s += row[u]
					} else {
						s += .54 * row[u]
					}
				}
				return s
			}
			best, cost := v, score(v)
			for j, u := range near[:4] {
				if u == v || u == best || p.inks[u].zone != 1 || loss[old*n+u] >= cost || j > 0 && u == near[j-1] {
					continue
				}
				if s := score(u); s+.0001 < cost {
					best, cost = u, s
				}
			}
			if best != v {
				a[i] = best
				changed++
			}
		}
		if changed == 0 {
			break
		}
	}
}
