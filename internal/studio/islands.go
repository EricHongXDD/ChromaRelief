package studio

import (
	"math"
	"slices"
)

// 按真实面积而非固定像素数决定保留哪些小色块。线条不仅看面积，还要看跨度、
// 与邻色的色差以及是否落在眼睛、金字等高精度区域。
type painter struct {
	refined bool
	w, h    int
	mm      float64
	colors  []int
	special []byte
	inks    []finish
	stats   EngraveStats
}
type island struct {
	first, volume, span int
	detail              byte
}

func (p *painter) islands(strength float64) {
	p.mergeIslands(strength, nil)
}

func (p *painter) mergeIslands(strength float64, allow func([]int, int) bool) {
	a, w := p.colors, p.w
	seen := make([]bool, len(a))
	var q []int
	var small []island
	hits := make([]int, len(p.inks))
	var around []int
	visit := func(first int, mark bool) (int, byte) {
		q = append(q[:0], first)
		seen[first] = mark
		u := a[first]
		x0, x1, y0, y1 := w, 0, p.h, 0
		fine := byte(0)
		add := func(next int) {
			c := a[next]
			if c == u {
				if seen[next] != mark {
					q = append(q, next)
					seen[next] = mark
				}
			} else if !mark {
				if hits[c] == 0 {
					around = append(around, c)
				}
				hits[c]++
			}
		}
		for head := 0; head < len(q); head++ {
			i := q[head]
			fine = max(fine, p.special[i])
			x, y := i%w, i/w
			x0 = min(x0, x)
			x1 = max(x1, x)
			y0 = min(y0, y)
			y1 = max(y1, y)
			if x > 0 {
				add(i - 1)
			}
			if x < w-1 {
				add(i + 1)
			}
			if y > 0 {
				add(i - w)
			}
			if i+w < len(a) {
				add(i + w)
			}
		}
		return max(x1-x0+1, y1-y0+1), fine
	}
	maxArea := .9 * strength / (p.mm * p.mm)
	for i := range a {
		if seen[i] {
			continue
		}
		span, fine := visit(i, true)
		p.stats.Islands++
		if float64(len(q)) < maxArea {
			small = append(small, island{i, len(q), span, fine})
		}
	}
	slices.SortStableFunc(small, func(a, b island) int { return a.volume - b.volume })
	for _, s := range small {
		if !seen[s.first] {
			continue
		}
		from := a[s.first]
		ink := p.inks[from]
		threshold := .35
		if ink.zone == 0 || ink.zone == 3 {
			threshold = .76
		}
		if ink.zone == 2 {
			threshold = .19
		}
		if s.detail != 0 {
			threshold = .125
		}
		area := float64(s.volume) * p.mm * p.mm
		if area >= threshold*strength {
			continue
		}
		around = around[:0]
		span, _ := visit(s.first, false)
		best, score := from, -1.
		strongest, contact := 0, 0.
		for _, c := range around {
			weight := hits[c]
			d := math.Sqrt(sqDist(ink.lab, p.inks[c].lab))
			if weight > strongest {
				strongest = weight
				contact = d
			}
			value := float64(weight) / (14. + d)
			if p.inks[c].zone == ink.zone {
				value *= 1.4
			}
			if value > score {
				best, score = c, value
			}
			hits[c] = 0
		}
		// 已经长大的连通块不做二次吞并。高对比线条按最小可见长度保护。
		if float64(len(q))*p.mm*p.mm >= threshold*strength || best == from {
			continue
		}
		minArea := .105
		if p.refined && s.detail != 2 {
			minArea = .30
			if s.detail == 1 || ink.zone == 2 {
				minArea = .18
			}
		}
		if contact > 25 && float64(span)*p.mm > .83 && area >= minArea {
			continue
		}
		if allow != nil && !allow(q, best) {
			continue
		}
		for _, i := range q {
			a[i] = best
		}
		p.stats.Removed++
		p.stats.Recolored += len(q)
	}
}

// 计算局部众数时把图案边缘和细线分别处理。滤掉阴影边缘产生的第三种过渡色，
// 但不剪短已有宽度的眼线、字笔和发丝。
func (p *painter) polish(rounds int) {
	w, a := p.w, p.colors
	buf := make([]int, len(a))
	hits := make([]int, len(p.inks))
	for pass := 0; pass < rounds; pass++ {
		copy(buf, a)
		for i := w + 1; i < len(a)-w-1; i++ {
			if i%w == 0 || i%w == w-1 {
				continue
			}
			u := a[i]
			if u == a[i-1] && u == a[i+1] && u == a[i-w] && u == a[i+w] {
				continue
			}
			list := [8]int{a[i-1], a[i+1], a[i-w], a[i+w], a[i-w-1], a[i-w+1], a[i+w-1], a[i+w+1]}
			top := list[0]
			for _, j := range list {
				hits[j]++
				if hits[j] > hits[top] {
					top = j
				}
			}
			if hits[u] <= 1 || hits[u] <= 2 && hits[top] >= 4 || hits[u] == 3 && hits[top] == 5 && pass == 0 {
				if p.special[i] == 0 || hits[u] <= 1 || hits[top] > 5 {
					buf[i] = top
				}
			}
			for _, j := range list {
				hits[j] = 0
			}
		}
		copy(a, buf)
	}
}
