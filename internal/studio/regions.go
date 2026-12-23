package studio

import (
	"math"
	"slices"
)

// 对同一整块区域重新比较几种近似配方。代价按面积和实际共边长度计算。
// 很小的色块更倾向沿用邻接配方；五官处降低换色代价，避免把眼线磨成肤色。
func (p *painter) simplifyPatches(src []uint32, b swatchBook, strength float64) {
	w, a := p.w, p.colors
	n := len(b.inks)
	edges := make([]float64, n*n)
	for _, u := range b.paint {
		for v, other := range b.inks {
			if v == 0 || u == v {
				continue
			}
			count := 0
			for k := range min(len(b.inks[u].colors), len(other.colors)) {
				if b.inks[u].colors[k] != other.colors[k] {
					count++
				}
			}
			edges[u*n+v] = 1.6 + float64(count)
		}
	}
	seen := make([]bool, len(a))
	count := make([]int, n)
	var neighbors, queue []int
	for i, from := range a {
		if seen[i] || b.inks[from].zone != 1 {
			continue
		}
		queue = append(queue[:0], i)
		seen[i] = true
		neighbors = neighbors[:0]
		var red, green, blue, weight int
		fine := byte(0)
		visit := func(j int) {
			v := a[j]
			if v == from {
				if !seen[j] {
					queue = append(queue, j)
					seen[j] = true
				}
			} else {
				if count[v] == 0 {
					neighbors = append(neighbors, v)
				}
				count[v]++
			}
		}
		for k := 0; k < len(queue); k++ {
			j := queue[k]
			fine = max(fine, p.special[j])
			x := j % w
			if x > 0 {
				visit(j - 1)
			}
			if x+1 < w {
				visit(j + 1)
			}
			if j >= w {
				visit(j - w)
			}
			if j+w < len(a) {
				visit(j + w)
			}
			c := src[j]
			// 轮廓处原图常带光影和抗锯齿，块内部的色调应占主要权重。
			mass := 1
			if x > 0 && x+1 < w && j >= w && j+w < len(a) && a[j-1] == from && a[j+1] == from && a[j-w] == from && a[j+w] == from {
				mass = 4
			}
			weight += mass
			red += mass * int(c>>16)
			green += mass * int(c>>8&255)
			blue += mass * int(c&255)
		}
		attr := func(v int) uint32 { return uint32((v + weight/2) / weight) }
		q := lab(attr(red)<<16 | attr(green)<<8 | attr(blue))
		// 只在已有的配方和区域之间转移，禁止跨越金色、字形与背景的台阶。
		smooth := strength * .69 / (float64(len(queue)) * p.mm)
		if fine == 1 {
			smooth *= .44
		}
		if fine == 2 {
			smooth *= .10
		}
		score := func(v int) float64 {
			delta := 0.
			for _, j := range neighbors {
				delta += float64(count[j]) * edges[v*n+j]
			}
			col := b.inks[v].lab
			return printCost(q, col, math.Inf(1)) + .24*de00sq(b.inks[from].lab, col) + smooth*delta
		}
		best, cost := from, score(from)
		candidates := b.paint
		if fine == 2 {
			candidates = neighbors
		}
		for _, v := range candidates {
			if v == from || b.inks[v].zone != 1 {
				continue
			}
			if fine != 0 && de00sq(b.inks[v].lab, b.inks[from].lab) > 64 {
				continue
			}
			if candidate := score(v); candidate+1. < cost {
				best, cost = v, candidate
			}
		}
		if best != from {
			for _, j := range queue {
				a[j] = best
			}
			if slices.Contains(neighbors, best) {
				p.stats.Removed++
			}
			p.stats.Recolored += len(queue)
		}
		for _, j := range neighbors {
			count[j] = 0
		}
	}
}
