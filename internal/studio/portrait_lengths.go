package studio

import (
	"context"
	"image"
	"math"
)

// 有发束穿过近景裁框时，再看一次包含肩部和衣服的广角分割。
// 仅从截断处沿相连、颜色相符的发丝延伸，不能让大范围模型自行选择另一位人物或衣服。
func (m *portraitMap) extendHair(ctx context.Context, src []uint32, j int) error {
	r := &m.people[j]
	if len(r.hair) == 0 {
		return nil
	}
	box := r.bounds
	core := box.Inset(max(2, int(.27*r.w)))
	if box.Max.Y == m.h && box.Min.X == 0 && box.Max.X == m.w {
		return nil
	}
	code := byte((j+1)<<3) | headHair
	var wave []int
	var colors [4096]int
	total := 0
	bin := func(c uint32) int { return int(c>>12&0xf00 | c>>8&0xf0 | c>>4&15) }
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			k := y*m.w + x
			if m.labels[k] != code {
				continue
			}
			total++
			if float64(y) < r.y-.14*r.h {
				continue
			}
			colors[bin(src[k])]++
			if y >= core.Max.Y && box.Max.Y < m.h || x <= core.Min.X && box.Min.X > 0 || x >= core.Max.X && box.Max.X < m.w {
				wave = append(wave, k)
			}
		}
	}
	if len(wave) < max(4, int(.035*r.w)) {
		return nil
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	wide, e := parseCrop(src, m.w, m.h, r.faceBox, max(r.w, r.h)*4.35, .282)
	if e != nil || wide == nil {
		return e
	}
	var valid [4096]bool
	for c, n := range colors {
		if n < max(3, total/5200) {
			continue
		}
		for dr := -1; dr <= 1; dr++ {
			for dg := -1; dg <= 1; dg++ {
				for db := -1; db <= 1; db++ {
					a, b, d := (c>>8)+dr, (c>>4&15)+dg, (c&15)+db
					if min(a, b, d) >= 0 && max(a, b, d) <= 15 {
						valid[a<<8|b<<4|d] = true
					}
				}
			}
		}
	}
	start := len(wave)
	span := wide.box
	seen := make([]bool, span.Dx()*span.Dy())
	width := m.w
	for head := 0; head < len(wave); head++ {
		a := wave[head]
		for _, step := range [4]int{-1, 1, -width, width} {
			k := a + step
			if k < 0 || k >= len(src) || m.labels[k] != 0 || k%width == 0 && step == 1 || k%width == width-1 && step == -1 {
				continue
			}
			x, y := k%width, k/width
			pt := image.Pt(x, y)
			if pt.In(core) || !pt.In(span) || !valid[bin(src[k])] {
				continue
			}
			n := (y-span.Min.Y)*span.Dx() + x - span.Min.X
			if seen[n] {
				continue
			}
			u, v := (float64(x)-r.x)/r.w, (float64(y)-r.y)/r.h
			if math.Abs(u) > 1.73 || v > .68 && math.Abs(u) < .23 {
				continue
			}
			sx, sy := (2*(x-span.Min.X)+1)*wide.side/(2*span.Dx()), (2*(y-span.Min.Y)+1)*wide.side/(2*span.Dy())
			idx := sy*wide.side + sx
			if wide.role[idx] != headHair || wide.certainty[idx] < 133 {
				continue
			}
			// 拒绝跨过强轮廓的捷径；在同一笔触上则可继续延伸。
			d := 0
			for c := 0; c < 3; c++ {
				a1 := int(byte(src[k]>>(8*c))) - int(byte(src[a]>>(8*c)))
				d += max(a1, -a1)
			}
			if d > 90 {
				continue
			}
			seen[n] = true
			q := lab(src[k])
			anchor := r.hair[0]
			sat, root := math.Hypot(q[1], q[2]), math.Hypot(anchor[1], anchor[2])
			if root > 12 && (sat < .26*root || (anchor[1]*q[1]+anchor[2]*q[2]) < .76*sat*root || q[0] < .44*anchor[0]) {
				continue
			}
			if root <= 12 && anchor[0] > 80 && (sat > 16 || q[0] < 68) {
				continue
			}
			if !r.hairColor(q) {
				continue
			}
			wave = append(wave, k)
		}
	}
	if len(wave)-start > total*2 {
		return nil
	}
	for _, k := range wave[start:] {
		m.labels[k] = code
		x, y := k%width, k/width
		r.bounds = r.bounds.Union(image.Rect(x, y, x+1, y+1))
	}
	return nil
}
