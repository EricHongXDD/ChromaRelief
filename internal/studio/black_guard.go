package studio

import (
	"context"
	"math"
	"strings"
)

func chroma(v Vec) float64 { return math.Hypot(v[1], v[2]) }

// 按实际使用的耗材限定每层候选，避免为了单个色块在该层新增一种耗材。
func (p *painter) protectColor(ctx context.Context, src []uint32, hints []hint, portrait *portraitMap, b swatchBook, o printStyle) error {
	base := o.colorSupport()
	allowed := make([][256]bool, len(b.steps))
	used := make([]bool, len(p.inks))
	for _, k := range p.colors {
		used[k] = true
	}
	ids := make(map[string]int)
	choices := make([][]finish, len(p.inks))
	for k, ink := range p.inks {
		if ink.zone == 1 {
			ids[ink.colors] = k
		}
		if used[k] && ink.zone == 1 {
			for i := range ink.colors {
				allowed[i][ink.colors[i]] = true
			}
		}
	}
	for k, ink := range p.inks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !used[k] || ink.zone != 1 || !strings.HasPrefix(ink.colors, base) {
			continue
		}
		layers := ink.colors[len(base):]
		if len(layers) != o.Depth || !strings.Contains(layers, "K") || !strings.ContainsAny(layers, "CMY") {
			continue
		}
		// 临时去掉薄层中的黑料，估计黑层对明度和彩度的影响。承托层不动。
		free := lab(o.reflectance(b.steps, base+strings.ReplaceAll(layers, "K", "")))
		if free[0]-ink.lab[0] < 1 && chroma(free)-chroma(ink.lab) < 1 {
			continue
		}
		choices[k] = o.blackAlternatives(b.steps, ink.colors, allowed)
	}
	return p.adjustPatches(ctx, src, hints, portrait, o, func(k int) bool {
		return len(choices[k]) != 0
	}, func(k int, target Vec, pixels []int) int {
		old := p.inks[k]
		best := guardedInk(old, target, choices[k])
		// 色块可能跨越衣褶暗部。大幅提亮时，要求九成以上像素确实偏暗。
		if best.lab[0] > old.lab[0]+1 {
			limit := 5
			if best.lab[0] > old.lab[0]+6 {
				limit = 10
			}
			dark := 0
			for _, i := range pixels {
				if lab(src[i])[0] < old.lab[0] {
					dark++
					if dark*limit >= len(pixels) {
						return k
					}
				}
			}
		}
		if id, ok := ids[best.colors]; ok {
			return id
		}
		if len(p.inks) >= 256 {
			return k
		}
		ids[best.colors] = len(p.inks)
		p.inks = append(p.inks, best)
		return len(p.inks) - 1
	})
}

// 最多改动三个薄层。自顶向下枚举，任一深度之上的黑层数都不能增加。
// 彩料只用原配方已有的色相，允许保留黑层并加强下方彩料。
func (o printStyle) blackAlternatives(steps []int, seq string, allowed [][256]bool) []finish {
	start := len(seq) - o.Depth
	buf := []byte(seq)
	changes := func(s string) int {
		n := 0
		for i := start; i < len(s); i++ {
			if s[i] != s[i-1] {
				n++
			}
		}
		return n
	}
	limit := max(4, changes(seq))
	var out []finish
	var visit func(int, int, int)
	visit = func(i, edits, removed int) {
		if i < start {
			if edits != 0 && changes(string(buf)) <= limit {
				s := string(buf)
				rgb := o.reflectance(steps, s)
				out = append(out, finish{colors: s, rgb: rgb, lab: lab(rgb), zone: 1})
			}
			return
		}
		buf[i] = seq[i]
		visit(i-1, edits, removed)
		if edits == 3 {
			return
		}
		if seq[i] == 'K' {
			removed++
		}
		for _, pigment := range []byte("CMYWK") {
			if seq[i] == pigment || !allowed[i][pigment] || pigment != 'W' && strings.IndexByte(seq[start:], pigment) < 0 {
				continue
			}
			next := removed
			if pigment == 'K' {
				if next == 0 {
					continue
				}
				next--
			}
			buf[i] = pigment
			visit(i-1, edits+1, next)
		}
	}
	visit(len(seq)-1, 0, 0)
	return out
}

// 目标色本就暗或接近中性时保留黑层。要求预测色差下降，限制提亮和偏色。
func guardedInk(old finish, target Vec, choices []finish) finish {
	want, base := chroma(target), chroma(old.lab)
	dl := target[0] - old.lab[0]
	if target[0] < 22 || want < 15 || dl < 2 && want-base < 4 {
		return old
	}
	best := old
	score := math.Sqrt(de00sq(target, old.lab)) - .2
	for _, c := range choices {
		v := c.lab
		sat := chroma(v)
		if math.Abs(v[0]-target[0]) > math.Abs(dl)+1 || v[0] > target[0]+2 && v[0] > old.lab[0] {
			continue
		}
		if sat < base-1 || sat > max(want+3, base) || v[1]*target[1]+v[2]*target[2] < .85*sat*want {
			continue
		}
		if !(dl >= 2 && v[0] >= old.lab[0]+1 || want-base >= 4 && sat >= base+1) {
			continue
		}
		if delta := math.Sqrt(de00sq(target, v)); delta < score {
			best, score = c, delta
		}
	}
	return best
}
