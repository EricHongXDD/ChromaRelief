package studio

import (
	"image"
	"math"
)

// 肤色提取只看等高的浅暖色配方。眼白、瞳孔高光、阴影线、口腔和发梢都不在色域内。
func complexionTone(f finish) bool {
	r, g, b := int(f.rgb>>16), int(f.rgb>>8&255), int(f.rgb&255)
	return f.zone == 1 && r >= 228 && g >= 201 && g <= 240 && b >= 190 && b <= 232 &&
		r-g >= 12 && r-g < 48 && g-b >= -2 && g-b < 28
}

// 参考轮廓只划定最大范围。脸颊处容易与浅色头发、抬起的手指相连，不能只用椭圆圈脸。
func insideFace(contour [][2]float64, x, y float64) bool {
	if len(contour) < 3 {
		return false
	}
	inside := false
	a := contour[len(contour)-1]
	for _, b := range contour {
		if (a[1] > y) != (b[1] > y) && x < a[0]+(y-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
			inside = !inside
		}
		a = b
	}
	return inside
}

func (p *painter) evenFaces(g artworkGuide, src []uint32) {
	if len(g.Cheeks) != len(g.Faces) || len(src) != len(p.colors) {
		return
	}
	for n, f := range g.Cheeks {
		var lip [4]float64
		if n < len(g.Mouths) {
			lip = g.Mouths[n]
		}
		p.evenFace(f.Skin, g.Faces[n], lip, src)
	}
}

func (p *painter) evenFace(anchor [2]float64, contour [][2]float64, lip [4]float64, src []uint32) {
	if len(contour) < 3 {
		return
	}
	sx, sy := float64(p.w)/590, float64(p.h)/850
	box := image.Rectangle{}
	for _, c := range contour {
		x, y := int(c[0]*sx), int(c[1]*sy)
		box = box.Union(image.Rect(x, y, x+1, y+1))
	}
	box = box.Intersect(image.Rect(0, 0, p.w, p.h))
	if box.Empty() {
		return
	}
	mask := make([]bool, box.Dx()*box.Dy())
	local := func(x, y int) int { return (y-box.Min.Y)*box.Dx() + x - box.Min.X }
	var q []int
	votes := make([]int, len(p.inks))
	best, total := 0, 0
	// 只从鼻侧可确认的肤色出发，避开原图中的深色边界和白色反光。
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			u, v := (float64(x)+.5)/sx, (float64(y)+.5)/sy
			sample := math.Abs(u-anchor[0]) <= 2.4 && math.Abs(v-anchor[1]) <= 2.4
			if sample {
				total++
			}
			idx := y*p.w + x
			id := p.colors[idx]
			c := src[idx]
			r, green, b := int(c>>16), int(c>>8&255), int(c&255)
			if !complexionTone(p.inks[id]) || r < 210 || green < 140 || b < 120 || !insideFace(contour, u, v) {
				continue
			}
			if sample {
				votes[id]++
				if votes[id] > votes[best] {
					best = id
				}
				q = append(q, idx)
			} else {
				mask[local(x, y)] = true
			}
		}
	}
	if best == 0 || votes[best]*3 < total {
		return
	}
	// 沿四邻域延伸至肤色自然边界。保留与主区隔离的眼睑、嘴内和发丝色块。
	height := len(p.inks[best].colors)
	for head := 0; head < len(q); head++ {
		idx := q[head]
		x, y := idx%p.w, idx/p.w
		for _, next := range [4]image.Point{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
			if !next.In(box) {
				continue
			}
			k := local(next.X, next.Y)
			if !mask[k] {
				continue
			}
			mask[k] = false
			i := next.Y*p.w + next.X
			if len(p.inks[p.colors[i]].colors) == height {
				q = append(q, i)
			}
		}
	}
	if len(q) < box.Dx()*box.Dy()/6 {
		return
	}
	for _, idx := range q {
		if p.colors[idx] != best && len(p.inks[p.colors[idx]].colors) == height {
			p.colors[idx] = best
			p.stats.Recolored++
		}
	}
	// 唇边一个孤立的浅色格会改变内墙走线，让小嘴中心露出底层黄料。
	// 只合并八邻域全由主肤色及深红唇线组成的单格，不增减唇线本身。
	if lip[2] <= 0 || lip[3] <= 0 {
		return
	}
	var isolated []int
	for y := max(1, int((lip[1]-lip[3])*sy)); y < min(p.h-1, int((lip[1]+lip[3])*sy)+1); y++ {
		for x := max(1, int((lip[0]-lip[2])*sx)); x < min(p.w-1, int((lip[0]+lip[2])*sx)+1); x++ {
			i := y*p.w + x
			ink := p.inks[p.colors[i]]
			if p.colors[i] == best || len(ink.colors) != height || !complexionTone(ink) {
				continue
			}
			u, v := (float64(x)+.5)/sx, (float64(y)+.5)/sy
			if !insideFace(contour, u, v) || math.Hypot((u-lip[0])/lip[2], (v-lip[1])/lip[3]) > 1 {
				continue
			}
			skin, edge := 0, 0
			for _, j := range [8]int{i - p.w - 1, i - p.w, i - p.w + 1, i - 1, i + 1, i + p.w - 1, i + p.w, i + p.w + 1} {
				if p.colors[j] == best {
					skin++
					continue
				}
				f := p.inks[p.colors[j]]
				r, g, b := int(f.rgb>>16), int(f.rgb>>8&255), int(f.rgb&255)
				if f.zone == 1 && len(f.colors) == height && g < 100 && r > max(g, b)+40 {
					edge++
				}
			}
			if skin >= 4 && edge >= 2 && skin+edge == 8 {
				isolated = append(isolated, i)
			}
		}
	}
	for _, i := range isolated {
		p.colors[i] = best
		p.stats.Recolored++
	}
}
