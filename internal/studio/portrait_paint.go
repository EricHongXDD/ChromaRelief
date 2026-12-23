package studio

import (
	"context"
	"math"
	"slices"
)

func (o printStyle) usePortraits() bool {
	return (o.Layout == 0 || o.Layout == 3) && o.Depth != 0 && (o.EvenSkin || o.RemoveBlush || o.CleanHair)
}

func (o printStyle) skipFace(j int) bool { return o.Excluded&(1<<j) != 0 }

func (r portraitRegion) blond() bool {
	for _, c := range r.hair {
		if c[0] > 58 && c[2] > 25 && c[2] > math.Abs(c[1]) {
			return true
		}
	}
	return false
}

// 在局部重新保护唇线、眼线及金发，结果只回写指定区域，背景与未启用的人物完全沿用原分色。
func (p *painter) restorePortrait(ctx context.Context, m *portraitMap, j int, src []uint32, b swatchBook, o printStyle) error {
	r := m.people[j]
	box := r.bounds
	w, h := box.Dx(), box.Dy()
	id := byte((j + 1) << 3)
	blond := o.CleanHair && r.blond()
	img := make([]uint32, w*h)
	hints := make([]hint, w*h)
	abs := func(n int) int { return (box.Min.Y+n/w)*p.w + box.Min.X + n%w }
	for i := range img {
		a := abs(i)
		img[i] = src[a]
		if m.labels[a]&^roleBits != id {
			continue
		}
		switch m.labels[a] & roleBits {
		case headHair:
			if blond {
				hints[i] = noGold
			}
		case faceEyes:
			if o.EvenSkin {
				hints[i] = eye | noGold
			}
		case faceLips:
			if o.EvenSkin {
				hints[i] = mouth | noGold
			}
		}
	}
	o.Layout = 0
	fine, e := preparePaint(ctx, img, w, h, p.mm, b, o, hints)
	if e != nil {
		return e
	}
	for i, hint := range hints {
		if hint == 0 {
			continue
		}
		a := abs(i)
		to := fine.colors[i]
		if hint == noGold && p.inks[p.colors[a]].zone != 2 {
			continue
		}
		if p.inks[to].zone != 1 || p.colors[a] == to {
			continue
		}
		p.colors[a] = to
		p.stats.Recolored++
	}
	return nil
}

func (p *painter) optimizePortraits(ctx context.Context, m *portraitMap, src []uint32, b swatchBook, o printStyle) error {
	m.excluded = o.Excluded
	before := make([]byte, len(p.colors))
	for i, c := range p.colors {
		before[i] = byte(c)
	}
	for j, r := range m.people {
		if e := ctx.Err(); e != nil {
			return e
		}
		if o.skipFace(j) {
			continue
		}
		if (o.EvenSkin && !r.photo) || (o.CleanHair && r.blond()) {
			if e := p.restorePortrait(ctx, m, j, src, b, o); e != nil {
				return e
			}
		}
		if o.EvenSkin {
			p.lipStroke(m, j, src, b)
		}
		if o.EvenSkin || o.RemoveBlush {
			p.smoothSkin(r, m.labels, j, src, b, o)
		}
		if o.EvenSkin {
			p.retainMarks(m, j, src, b)
		}
		if o.CleanHair && len(r.hair) > 0 {
			p.cleanStrands(r, m.labels, j, src, b, o)
		}
	}
	if o.CleanHair || o.EvenSkin {
		p.mendPortraitEdges(m, before, src, o)
		// 最后清理精细分割产生的孤点。只合并属于同一个人且整块都落在启用区域内的色块。
		p.mergeIslands(o.Merge, func(q []int, to int) bool {
			code := m.labels[q[0]]
			if code == 0 || o.skipFace(int(code>>3)-1) {
				return false
			}
			hair := code&roleBits == headHair
			if hair && !o.CleanHair || !hair && !o.EvenSkin {
				return false
			}
			// 金发与丝绸金相交时仅允许两类微小修正：恢复原装饰，或清除被截断的孤立金点。
			zone := p.inks[p.colors[q[0]]].zone
			restore := p.inks[to].zone != 1
			if restore || zone != 1 {
				if !hair || !m.people[int(code>>3)-1].blond() || float64(len(q))*p.mm*p.mm > .18 || zone != 2 && p.inks[to].zone != 2 {
					return false
				}
			}
			for _, i := range q {
				if restore && int(before[i]) != to {
					return false
				}
				v := m.labels[i]
				if v>>3 != code>>3 || (v&roleBits == headHair) != hair || v&roleBits == protectedFeature || v&roleBits == faceMark {
					return false
				}
				if v&roleBits == faceEyes || v&roleBits == faceLips {
					if float64(len(q))*p.mm*p.mm >= .085 {
						return false
					}
				}
			}
			if hair && p.strand(q, p.w, p.colors, src, func(v int) int { return v }) {
				return false
			}
			return true
		})
	}
	// 比较整理结束后的配方。若所有改动都已撤回，不改动切片参数。
	m.changed = !slices.EqualFunc(before, p.colors, func(a byte, b int) bool {
		return int(a) == b || p.inks[a].colors == p.inks[b].colors
	})
	return ctx.Err()
}

func (p *painter) portraitInk(q Vec, ids []int) (int, float64) {
	best, dist := 0, math.Inf(1)
	for _, j := range ids {
		col := p.inks[j].lab
		dl := col[0] - q[0]
		if .38*dl*dl >= dist {
			continue
		}
		d := de00sq(q, col) + .38*dl*dl
		if d < dist {
			best, dist = j, d
		}
	}
	return best, dist
}

// 以当前人物的肤色为中心。插画合并平坦肤色，照片保留光影变化，深肤色不套用固定浅色。
// 用原有色块的亮度分档，避免重新逐像素量化引入新的碎斑。
func (p *painter) smoothSkin(r portraitRegion, labels []byte, j int, src []uint32, b swatchBook, o printStyle) {
	id := byte((j + 1) << 3)
	base, cost := p.portraitInk(r.skin, b.paint)
	if base == 0 || cost > 23*23 {
		return
	}
	changed := 0
	var shades [256]int
	for y := r.bounds.Min.Y; y < r.bounds.Max.Y; y++ {
		for x := r.bounds.Min.X; x < r.bounds.Max.X; x++ {
			i := y*p.w + x
			cheek := labels[i] == id|faceCheek
			if !cheek && (!o.EvenSkin || labels[i] != id|faceSkin) {
				continue
			}
			old := p.colors[i]
			ink := p.inks[old]
			if ink.zone != 1 || p.special[i] == 2 || len(ink.colors) != len(p.inks[base].colors) {
				continue
			}
			dl := ink.lab[0] - r.skin[0]
			// 发梢、暗线、睫毛和嘴角即使落在分割的软边上也不覆盖。
			if dl < -22 || ink.lab[1]-r.skin[1] > 29 || math.Abs(ink.lab[2]-r.skin[2]) > 24 {
				continue
			}
			if cheek && !o.EvenSkin && ink.lab[1] < r.skin[1]+2 {
				continue
			}
			dst := base
			if r.photo || !cheek && math.Abs(dl) > 9 {
				if shades[old] == 0 {
					q := r.skin
					q[0] += dl * .86
					for k := 1; k < 3; k++ {
						q[k] += (ink.lab[k] - q[k]) * .36
					}
					shades[old], _ = p.portraitInk(q, b.paint)
				}
				dst = shades[old]
			}
			if dst == old || dst == 0 {
				continue
			}
			if q := lab(src[i]); math.Abs(q[0]-p.inks[dst].lab[0]) > 18 || q[0] < r.skin[0]-20 {
				continue
			}
			p.colors[i] = dst
			changed++
		}
	}
	p.stats.Recolored += changed
}

// 旧版验证过的薄层组合可作为相近发色的补充。其他发色仍然由上传图和实测档案决定。
func (r portraitRegion) ladder() string {
	if len(r.hair) == 0 || r.photo {
		return ""
	}
	v := r.hair[0]
	switch {
	case r.blond() && v[2] > 21:
		return "honey"
	case v[1] < -12 && v[2] > -7 && v[2] < -v[1]*1.4:
		return "jade"
	case v[2] < -12 && math.Abs(v[1]) < -v[2]*.9:
		return "blue"
	case v[0] > 80 && math.Hypot(v[1], v[2]) < 12:
		if v[1] > 4 {
			return "pearl"
		}
		return "snow"
	}
	return ""
}

func (p *painter) cleanStrands(r portraitRegion, labels []byte, j int, src []uint32, b swatchBook, o printStyle) {
	style := hairTones(r.ladder(), o.Depth)
	preferred := p.hairInks(o, b, style)
	// 四周留空，图像边缘的发丝也能安全执行连通域检查。
	box := r.bounds.Inset(-1)
	w := box.Dx()
	out := make([]int, w*box.Dy())
	absolute := func(a int) int { return (box.Min.Y+a/w)*p.w + box.Min.X + a%w }
	code := byte((j+1)<<3) | headHair
	type hairBin struct {
		mass int
		sum  Vec
	}
	bins := make([]hairBin, len(p.inks))
	// 一条已成形的发束是一个整体。只替换整块被识别的连通区，避免沿分割软边切出细碎新轮廓。
	seen := make([]bool, len(out))
	var wave []int
	for n := range out {
		if seen[n] || n%w == 0 || n%w == w-1 || n < w || n >= len(out)-w {
			continue
		}
		a := absolute(n)
		if labels[a] != code || p.inks[p.colors[a]].zone != 1 {
			continue
		}
		wave = append(wave[:0], n)
		seen[n] = true
		old := p.colors[a]
		hits, block := 0, false
		var sum Vec
		for k := 0; k < len(wave); k++ {
			v := wave[k]
			i := absolute(v)
			if labels[i] == code {
				hits++
				q := lab(src[i])
				for d := range sum {
					sum[d] += q[d]
				}
			} else if labels[i] != 0 {
				block = true
			}
			for _, step := range [4]int{-1, 1, -w, w} {
				u := v + step
				if seen[u] {
					continue
				}
				if u%w == 0 || u%w == w-1 || u < w || u >= len(out)-w {
					block = true
					continue
				}
				if p.colors[absolute(u)] == old {
					wave = append(wave, u)
					seen[u] = true
				}
			}
		}
		if block || hits*10 < len(wave)*8 {
			continue
		}
		for _, u := range wave {
			out[u] = old
			labels[absolute(u)] = code
		}
		aBin := &bins[old]
		aBin.mass += hits
		for k := range sum {
			aBin.sum[k] += sum[k]
		}
	}

	// 按已可打印的整片配方选择候选色，避免把同一条细发丝拆成多段。
	order := slices.Clone(b.paint)
	slices.SortStableFunc(order, func(a, b int) int { return bins[b].mass - bins[a].mass })
	var ramp []int
	replacements := make([]int, len(p.inks))
	for _, a := range order {
		bin := bins[a]
		if bin.mass == 0 {
			break
		}
		q := bin.sum
		for k := range q {
			q[k] = .8*q[k]/float64(bin.mass) + .2*p.inks[a].lab[k]
		}
		selected := a
		if len(preferred) > 0 {
			id, cost := p.portraitInk(q, preferred)
			old := de00sq(q, p.inks[a].lab)
			if cost < min(16*16, old+68) {
				selected = id
			}
		}
		nearest, d := p.portraitInk(q, ramp)
		if d < 36 && math.Abs(p.inks[nearest].lab[0]-p.inks[selected].lab[0]) < 5 {
			selected = nearest
		}
		replacements[a] = selected
		if !slices.Contains(ramp, selected) {
			ramp = append(ramp, selected)
		}
	}
	for n, a := range out {
		if a != 0 {
			out[n] = replacements[a]
		}
	}
	p.joinHair(out, w, src, absolute, o.Merge*style.merge, 0)
	changed := 0
	for n, id := range out {
		if id == 0 {
			continue
		}
		i := absolute(n)
		if p.colors[i] != id {
			p.colors[i] = id
			changed++
		}
	}
	p.stats.Recolored += changed
}
