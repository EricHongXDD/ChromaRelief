package studio

import (
	"context"
	"math"
)

// 其他版式没有年画分区。只在整片连通区域平均颜色偏灰时尝试添加高彩度配方，
// 限制原稿色差与明度变化，避免把肤色、金色和高光一并染色。
func (p *painter) boostCoolPatches(ctx context.Context, src []uint32, hints []hint, portrait *portraitMap, b swatchBook, o printStyle) error {
	candidates := p.hairInks(o, b, hairStyle{shades: "YCW CCCYW CYKW YCWK YCKK YCKKK CCMCW MCCCCW CMCWW CCMCK CMCKK CCCWK MMC"})
	return p.adjustPatches(ctx, src, hints, portrait, o, func(k int) bool {
		c := p.inks[k].lab
		return c[1] <= -6 || c[2] <= -10
	}, func(k int, target Vec, _ []int) int {
		return p.coolInk(k, target, candidates)
	})
}

// 整个连通色块只选一次配方，不在色块内重新划分轮廓。
func (p *painter) adjustPatches(ctx context.Context, src []uint32, hints []hint, portrait *portraitMap, o printStyle, accept func(int) bool, choose func(int, Vec, []int) int) error {
	seen := make([]bool, len(src))
	var q []int
	for start, k := range p.colors {
		if start%16384 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		if seen[start] || p.inks[k].zone != 1 || !accept(k) {
			continue
		}
		seen[start] = true
		q = append(q[:0], start)
		var sum Vec
		eligible := true
		for j := 0; j < len(q); j++ {
			if j%16384 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			i := q[j]
			if hints[i]&(eye|mouth) != 0 || p.special[i] == 2 || o.ColorStrategy == "protect" && p.special[i] != 0 {
				eligible = false
			}
			if portrait != nil && i < len(portrait.labels) {
				tag := portrait.labels[i]
				if tag != 0 && (tag&roleBits != headHair || o.skipFace(int(tag>>3)-1)) {
					eligible = false
				}
			}
			if eligible {
				for c, v := range lab(src[i]) {
					sum[c] += v
				}
			}
			for _, n := range [...]int{i - p.w, i + p.w, i - 1, i + 1} {
				if n < 0 || n >= len(src) || seen[n] || p.colors[n] != k || n/p.w != i/p.w && n%p.w != i%p.w {
					continue
				}
				seen[n] = true
				q = append(q, n)
			}
		}
		if !eligible || float64(len(q))*p.mm*p.mm < .55 {
			continue
		}
		for c := range sum {
			sum[c] /= float64(len(q))
		}
		pick := choose(k, sum, q)
		if pick != k {
			for _, i := range q {
				p.colors[i] = pick
			}
		}
	}
	return ctx.Err()
}

func (p *painter) coolInk(from int, target Vec, choices []int) int {
	old := p.inks[from].lab
	chroma := func(c Vec) float64 { return math.Hypot(c[1], c[2]) }
	want, base := chroma(target), chroma(old)
	if want < base+3 || want < 14 || !(target[2] < -12 || target[1] < -10 && target[2] < want*.8) {
		return from
	}
	start := math.Sqrt(de00sq(old, target))
	best, score := from, start+.22*(want-base)
	for _, k := range choices {
		v := p.inks[k].lab
		c := chroma(v)
		if c < base+1 || c > want+3 || math.Abs(v[0]-old[0]) > 5 {
			continue
		}
		delta := math.Sqrt(de00sq(v, target))
		loss := delta + .22*math.Abs(want-c)
		if delta <= start+.5 && loss < score {
			best, score = k, loss
		}
	}
	return best
}
