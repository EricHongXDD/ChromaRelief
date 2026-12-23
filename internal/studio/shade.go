package studio

import (
	"image"
	"image/color"
	"math"
	"slices"
)

// 从网格使用的同一份矢量边重新计算采样点，避免预览保留已经消去的像素台阶。
func vectorRaster(p PrintPlan, w, h int) []uint16 {
	type crossing struct {
		x     int
		label uint16
	}
	rows := make([][]crossing, h)
	sx, sy := float64(w)/float64(p.W*subpixel), float64(h)/float64(p.H*subpixel)
	for _, e := range p.art.paths.edges {
		a, b, label := e.a, e.b, e.r
		if a.y == b.y {
			continue
		}
		if a.y > b.y {
			a, b = b, a
			label = e.l
		}
		first := max(0, int(math.Ceil(float64(a.y)*sy-.5)))
		limit := min(h, int(math.Ceil(float64(b.y)*sy-.5)))
		for y := first; y < limit; y++ {
			t := ((float64(y)+.5)/sy - float64(a.y)) / float64(b.y-a.y)
			x := int(math.Ceil(sx*(float64(a.x)+t*float64(b.x-a.x)) - .5))
			rows[h-1-y] = append(rows[h-1-y], crossing{min(w, max(0, x)), uint16(label)})
		}
	}
	out := make([]uint16, w*h)
	for y, row := range rows {
		slices.SortStableFunc(row, func(a, b crossing) int { return a.x - b.x })
		// 恰好落在多条边交点时，以相邻原始格作消歧，不把异常扩散至下一条轮廓。
		for i := 0; i+1 < len(row); i++ {
			a, b := row[i], row[i+1]
			if a.x >= b.x {
				continue
			}
			val := a.label
			if val == 0 || i > 0 && row[i-1].x == a.x {
				px := (a.x + b.x) * p.W / (2 * w)
				py := y * p.H / h
				val = uint16(p.art.col[py*p.W+px])
			}
			for x := a.x; x < b.x; x++ {
				out[y*w+x] = val
			}
		}
	}
	return out
}

// 模拟左上方的面光源。使用真实毫米比例的遮挡、边缘明暗和弱方向性丝绸反光。
// 丝绸反射受具体品牌、走线和光源影响；这里只提供几何与配色的参考。
func reliefProof(p PrintPlan, long int) *image.NRGBA {
	w := int(math.Round(float64(long) * float64(p.W) / float64(max(p.W, p.H))))
	h := int(math.Round(float64(long) * float64(p.H) / float64(max(p.W, p.H))))
	labels := vectorRaster(p, w, h)
	z := make([]int, len(labels))
	levels := append([]int{20, 20}, p.Steps...)
	for i := 1; i < len(levels); i++ {
		levels[i] += levels[i-1]
	}
	height := make([]int, len(p.art.inks))
	gold := make([]bool, len(height))
	for i, f := range p.art.inks {
		// 通用版式可能只用到背板或人物配方，调色表中其余高台没有实际打印层。
		if len(f.colors) == 0 || len(f.colors) > len(levels) {
			continue
		}
		height[i] = levels[len(f.colors)-1]
		gold[i] = f.colors[len(f.colors)-1] == 'G'
	}
	for i, v := range labels {
		z[i] = height[v]
	}
	type step struct{ dx, dy, dh int }
	scale := float64(long) / p.Long
	var rays [7][]step
	for k := range rays {
		u := float64(k) - 3
		ang := .94 + .11*u
		for i := 1; i <= int(3.5*scale); i++ {
			d := float64(i)
			rays[k] = append(rays[k], step{int(math.Round(-math.Cos(ang) * d)), int(math.Round(-math.Sin(ang) * d)), int((.60 + .035*u) * 100 * d / scale)})
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	high := levels[len(levels)-1]
	at := func(x, y int) int {
		if x < 0 || y < 0 || x >= w || y >= h {
			return 0
		}
		return z[y*w+x]
	}
	v8 := func(x float64) byte { return byte(min(255., max(0., x+.5))) }
	for i, v := range labels {
		x, y := i%w, i/w
		occluded := 0
		if z[i] < high {
			for _, ray := range rays {
				for _, s := range ray {
					if z[i]+s.dh >= high {
						break
					}
					if at(x+s.dx, y+s.dy) > z[i]+s.dh {
						occluded++
						break
					}
				}
			}
		}
		bump := max(1, int(math.Round(scale*.125)))
		points := [4]int{at(x-bump, y), at(x, y-bump), at(x+bump, y), at(x, y+bump)}
		light := 1. - .32*float64(occluded)/float64(len(rays))
		shine := 0.
		for n, d := range points {
			if d > z[i] {
				light -= .04
			}
			if d < z[i] {
				if n < 2 {
					shine += .105
				} else {
					light -= .09
				}
			}
		}
		rgb := p.art.inks[v].rgb
		r, g, b := float64(rgb>>16), float64(rgb>>8&255), float64(rgb&255)
		if gold[v] {
			u := (float64(x) + .58*float64(y)) / float64(long)
			shine += .14 * math.Pow(.5+.5*math.Cos(17*u-4), 3)
			shine += .09 * math.Pow(.5+.5*math.Cos(38*u+1), 4)
			stripe := .017 * math.Sin(2*math.Pi*.7071*float64(x+y)/(.4*scale))
			light += stripe + .05*math.Sin(22*u)
		}
		out.SetNRGBA(x, y, color.NRGBA{v8((r*(1-shine) + shine*255) * light), v8((g*(1-shine) + shine*255) * light), v8((b*(1-shine) + shine*255) * light), 255})
	}
	return out
}
