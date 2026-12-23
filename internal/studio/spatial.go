package studio

import (
	"math"
	"math/bits"
)

// 计算两条配方在多少个实体层上的用料不同，用于估计额外边界。
func changes(a, b uint64) int {
	d := a ^ b
	return bits.OnesCount64((d | d>>1 | d>>2 | d>>3) & 0x1111111111)
}

// 正反各扫描一次。仅考虑相邻且同高度、同类别的配方，独立耗材与透明位置锁定。
// 限制单点相对初始分区配方的额外色差，避免用平滑操作抹去高对比轮廓。
func (a *adaptiveFrame) coalesce(chosen []Point) []int {
	if a.width == 0 {
		return a.target
	}
	result := append([]int(nil), a.target...)
	f := a.frame
	for pass := 0; pass < 2; pass++ {
		for n := range f.Pixels {
			p := n
			if pass != 0 {
				p = len(f.Pixels) - 1 - n
			}
			src := f.Pixels[p]
			if src < 0 || a.locked[p] {
				continue
			}
			var near [4]int
			count := 0
			for _, q := range [4]int{p - 1, p + 1, p - a.width, p + a.width} {
				if q < 0 || q >= len(result) || q == p-1 && p%a.width == 0 || q == p+1 && q%a.width == 0 || f.Pixels[q] < 0 || a.locked[q] || a.tops[p] != a.tops[q] || a.zones[p] != a.zones[q] {
					continue
				}
				near[count] = result[q]
				count++
			}
			if count < 2 {
				continue
			}
			v := f.targetLab(src)
			original := math.Sqrt(sqDist(chosen[a.target[p]].Lab, v))
			best := math.Inf(1)
			for i := -1; i < count; i++ {
				id := result[p]
				if i >= 0 {
					id = near[i]
				}
				d := math.Sqrt(sqDist(chosen[id].Lab, v))
				if d > original+3 {
					continue
				}
				for _, other := range near[:count] {
					d += .45 * float64(changes(chosen[id].Code, chosen[other].Code))
				}
				if d < best {
					best = d
					result[p] = id
				}
			}
		}
	}
	return result
}

// 统计每种颜色与更大色块的共边数，避免把不相邻的颜色当作连续走线。
func (g *paintGroup) adjacency(a *adaptiveFrame, base int) {
	if g.fixed || a.width < 1 {
		return
	}
	g.edges = make([][]int, len(g.colors))
	for i := range g.edges {
		g.edges[i] = make([]int, i)
	}
	for _, p := range g.samples {
		i := a.target[p] - base
		for _, q := range [4]int{p - 1, p + 1, p - a.width, p + a.width} {
			if q < 0 || q >= len(a.target) || a.frame.Pixels[q] < 0 || q == p-1 && p%a.width == 0 || q == p+1 && q%a.width == 0 {
				continue
			}
			j := a.target[q] - base
			if j >= 0 && j < i {
				g.edges[i][j]++
			}
		}
	}
}

// 在相近预测色内优先共用下层配方，减少被上层遮挡的短线和每层所需的喷头数。
func (g *paintGroup) reduceEdges(j int, chosen, pts []Point, used []uint16, first Point) Point {
	if len(g.edges) == 0 {
		return first
	}
	var total int
	for _, n := range g.edges[j] {
		total += n
	}
	v := g.colors[j].Lab
	limit := math.Sqrt(sqDist(v, first.Lab)) + 1
	best := math.Inf(1)
	hit := first
	for i := range pts {
		p := &pts[i]
		d := math.Sqrt(sqDist(v, p.Lab))
		if d > limit {
			continue
		}
		code := p.Code
		for k := g.window.end - 1; k >= g.window.start; k-- {
			if used[k]&(1<<(code&15)) == 0 {
				d += .8
			}
			code >>= 4
		}
		for prev, n := range g.edges[j] {
			if n > 0 {
				d += 1.05 * float64(n*changes(p.Code, chosen[prev].Code)) / float64(total)
			}
		}
		if d < best {
			best = d
			hit = *p
		}
	}
	return hit
}
