package studio

import (
	"image"
	"math"
)

// 检查面部下半段的原始笔画。只在检测到唇线的地方加宽到喷嘴可表现的尺度，
// 不用固定弧线补画笑容。对照片、没有明显嘴线的画面和开口较大的嘴保留原始明暗。
func (p *painter) lipStroke(m *portraitMap, j int, src []uint32, b swatchBook) {
	r := m.people[j]
	if r.photo || r.w < 38 {
		return
	}
	box := image.Rect(int(r.x-r.w*.21), int(r.y+r.h*.075), int(r.x+r.w*.21), int(r.y+r.h*.305)).Intersect(r.bounds)
	if box.Empty() {
		return
	}
	id := byte((j + 1) << 3)
	var seeds []image.Point
	var edge image.Rectangle
	var sum Vec
	var rows [64]int
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			k := y*p.w + x
			kind := m.labels[k]
			if kind&^roleBits != id || kind&roleBits == faceEyes || kind&roleBits == headHair {
				continue
			}
			q := lab(src[k])
			dl, da := r.skin[0]-q[0], q[1]-r.skin[1]
			if !(dl > 18 || dl > 5.5 && da > 5) {
				continue
			}
			if kind&roleBits != faceLips && (math.Abs(float64(x)-r.x) > .15*r.w || float64(y) > r.y+.30*r.h) {
				continue
			}
			seeds = append(seeds, image.Pt(x, y))
			rows[int((float64(y)-r.y)/r.h*64)]++
		}
	}
	// 用局部投影隔开鼻尖、下颌的阴影和真实唇线。
	row, score := 0, 0.
	for y := 9; y <= 18; y++ {
		count := 0
		for k := -3; k <= 3; k++ {
			count += rows[y+k] * (5 - max(k, -k))
		}
		s := float64(count) / (1 + math.Pow(float64(y-14)/4, 2))
		if s > score {
			row, score = y, s
		}
	}
	line := seeds[:0]
	for _, pt := range seeds {
		if math.Abs((float64(pt.Y)-r.y)/r.h-float64(row)/64) > .071 {
			continue
		}
		q := lab(src[pt.Y*p.w+pt.X])
		for k := range sum {
			sum[k] += q[k]
		}
		line = append(line, pt)
		edge = edge.Union(image.Rectangle{Min: pt, Max: pt.Add(image.Pt(1, 1))})
	}
	seeds = line
	if len(seeds) < 4 || edge.Dx() < 2*edge.Dy() || float64(edge.Dx()) < .035*r.w || float64(edge.Dy()) > .135*r.h || float64(edge.Dx()) > .365*r.w {
		return
	}
	for k := range sum {
		sum[k] /= float64(len(seeds))
	}
	sum[0] = min(sum[0], max(12, r.skin[0]-39))
	target, _ := p.portraitInk(sum, b.paint)
	if target == 0 || p.inks[target].lab[0] >= r.skin[0]-18 {
		return
	}
	radius := min(2, max(1, int(math.Round(.125/p.mm))))
	for _, q := range seeds {
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				x, y := q.X+dx, q.Y+dy
				if dx*dx+dy*dy > radius*radius || !image.Pt(x, y).In(box) {
					continue
				}
				i := y*p.w + x
				if m.labels[i]&^roleBits != id || m.labels[i]&roleBits == headHair || m.labels[i]&roleBits == faceEyes {
					continue
				}
				m.labels[i] = id | faceLips
				f := p.inks[p.colors[i]]
				if f.zone == 1 && f.lab[0] > p.inks[target].lab[0]+5 {
					p.colors[i] = target
					p.stats.Recolored++
				}
			}
		}
	}
}
