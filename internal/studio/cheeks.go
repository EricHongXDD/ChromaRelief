package studio

import (
	"image"
	"math"
)

// 坐标沿用 590 × 850 版式。每张脸在鼻侧取一次样，两颊分别限界。
// 只改变已分配的等高人物配方，不改变全图取样、自动色盘或装饰高度。
type cheekGuide struct {
	Skin        [2]float64
	Left, Right [4]float64
}

func skinTone(f finish) (int, bool) {
	r, g, b := int(f.rgb>>16), int(f.rgb>>8&255), int(f.rgb&255)
	return r - g, f.zone == 1 && r >= 226 && g >= 166 && g <= 240 && b >= 145 && b <= 236 && r-g >= 12 && g+5 >= b && g-b <= 43
}

func (p *painter) matchCheeks(faces []cheekGuide) {
	sx, sy := float64(p.w)/590, float64(p.h)/850
	box := func(x0, y0, x1, y1 float64) image.Rectangle {
		return image.Rect(int(math.Floor(sx*x0)), int(math.Floor(sy*y0)), int(math.Ceil(sx*x1)), int(math.Ceil(sy*y1))).Intersect(image.Rect(0, 0, p.w, p.h))
	}
	for _, face := range faces {
		cx, cy := face.Skin[0], face.Skin[1]
		sample := box(cx-2.4, cy-2.4, cx+2.4, cy+2.4)
		votes := make([]int, len(p.inks))
		best := 0
		for y := sample.Min.Y; y < sample.Max.Y; y++ {
			for x := sample.Min.X; x < sample.Max.X; x++ {
				id := p.colors[y*p.w+x]
				if d, ok := skinTone(p.inks[id]); ok && d < 47 {
					votes[id]++
					if votes[id] > votes[best] {
						best = id
					}
				}
			}
		}
		// 肤色样区缺失或被其它部件遮挡时跳过，避免对不匹配的稿件硬套肤色。
		if best == 0 || votes[best]*3 < sample.Dx()*sample.Dy() {
			continue
		}
		for _, rect := range [2][4]float64{face.Left, face.Right} {
			p.matchCheek(box(rect[0], rect[1], rect[2], rect[3]), best)
		}
	}
}

func (p *painter) matchCheek(box image.Rectangle, skin int) {
	if box.Empty() {
		return
	}
	base, _ := skinTone(p.inks[skin])
	width := box.Dx()
	seen := make([]bool, width*box.Dy())
	var q []int
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			first := (y-box.Min.Y)*width + x - box.Min.X
			if seen[first] {
				continue
			}
			from := p.colors[y*p.w+x]
			f := p.inks[from]
			if d, ok := skinTone(f); !ok || d < 32 || d <= base || len(f.colors) != len(p.inks[skin].colors) {
				continue
			}
			// 眼睛的保护椭圆包含部分下眼睑和颧骨。沿四邻域跟踪整块，
			// 至少六分之一露在保护区外才能替换，避免改到虹膜里的暖色和唇色。
			inside, feature := true, 0
			q = append(q[:0], y*p.w+x)
			seen[first] = true
			for j := 0; j < len(q); j++ {
				i := q[j]
				if p.special[i] == 2 {
					feature++
				}
				for _, n := range [4]int{i - 1, i + 1, i - p.w, i + p.w} {
					if n < 0 || n >= len(p.colors) || (n == i-1 && i%p.w == 0) || (n == i+1 && i%p.w == p.w-1) || p.colors[n] != from {
						continue
					}
					point := image.Pt(n%p.w, n/p.w)
					if !point.In(box) {
						inside = false
						continue
					}
					k := (point.Y-box.Min.Y)*width + point.X - box.Min.X
					if !seen[k] {
						seen[k] = true
						q = append(q, n)
					}
				}
			}
			if inside && (len(q)-feature)*6 >= len(q) {
				for _, i := range q {
					p.colors[i] = skin
				}
				p.stats.Recolored += len(q)
			}
		}
	}
}
