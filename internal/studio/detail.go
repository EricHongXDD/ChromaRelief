package studio

import (
	"encoding/json"
	"math"
	"slices"
)

func (p *painter) restoreFine(layout int, src []uint32, b swatchBook, opt printStyle) {
	if layout != 1 && layout != 2 {
		return
	}
	var designs []artworkGuide
	file, _ := assets.ReadFile("recipes/guides.json")
	if err := json.Unmarshal(file, &designs); err != nil {
		panic(err)
	}
	g := designs[layout-1]
	p.joinMarks(g.Joins)
	sx, sy := float64(p.w)/590, float64(p.h)/850
	dark := b.paint[0]
	for _, id := range b.paint {
		if b.inks[id].colors[len(b.inks[id].colors)-4:] == "MYMK" {
			dark = id
		}
	}
	// 对设计稿中特别细小的瞳孔反光按喷嘴直径保底。普通色块过滤不能吞掉这些白点。
	dot := func(x, y, r float64, id int) {
		for j := max(0, int(y-r)); j < min(p.h, int(y+r)+1); j++ {
			for i := max(0, int(x-r)); i < min(p.w, int(x+r)+1); i++ {
				u, v := float64(i)+.5-x, float64(j)+.5-y
				if u*u+v*v <= r*r {
					p.colors[j*p.w+i] = id
				}
			}
		}
	}
	for _, c := range g.Gleam {
		dot(c[0]*sx, c[1]*sy, max(1.6, c[2]/p.mm*.54), b.paint[0])
	}
	// 花蕊也是细小的独立金饰。只在设计稿标注的花心邻域恢复原图包含的亮黄色点。
	// 对每颗花蕊按亮区重心定位，保证其直径足以由一条外墙打印。
	seen := make([]bool, len(src))
	for _, bud := range g.Buds {
		x, y := int(bud[0]*sx), int(bud[1]*sy)
		r := max(1, int(6.8*sx))
		bright := func(j int) bool {
			if j < 0 || j >= len(src) || (j%p.w-x)*(j%p.w-x)+(j/p.w-y)*(j/p.w-y) > r*r {
				return false
			}
			c := src[j]
			return c>>16 >= 218 && c>>8&255 >= 150 && c>>8&255 >= (c&255)+12
		}
		var q []int
		for v := max(0, y-r); v <= min(p.h-1, y+r); v++ {
			for u := max(0, x-r); u <= min(p.w-1, x+r); u++ {
				i := v*p.w + u
				if seen[i] || !bright(i) {
					continue
				}
				q = append(q[:0], i)
				seen[i] = true
				cx, cy := 0, 0
				for k := 0; k < len(q); k++ {
					j := q[k]
					cx += j % p.w
					cy += j / p.w
					for _, n := range [4]int{j - 1, j + 1, j - p.w, j + p.w} {
						if bright(n) && !seen[n] {
							seen[n] = true
							q = append(q, n)
						}
					}
				}
				if a := float64(len(q)) * p.mm * p.mm; a >= .025 && a <= .9 {
					dot(float64(cx)/float64(len(q))+.5, float64(cy)/float64(len(q))+.5, max(1.2, .25/p.mm), b.gold)
				}
			}
		}
	}
	// 对细微笑线沿列抽取局部最暗点。用相邻样本修复短缺口，保留设计稿有意留下的空白。
	for _, m := range g.Mouths {
		if m[2] < 2.5*m[3] {
			continue
		}
		x, y, rx, ry := int(m[0]*sx), int(m[1]*sy), int(m[2]*sx), int(m[3]*sy)
		if rx < 4 || ry < 1 {
			continue
		}
		last, prev := -1, 0
		path := make([]int, 2*rx+1)
		for i := -rx; i <= rx; i++ {
			best := 180
			for j := -ry; j <= ry; j++ {
				a := src[(y+j)*p.w+x+i]
				r, g := int(a>>16), int(a>>8&255)
				if g < best && r-g > 36 {
					path[i+rx] = y + j
					best = g
				}
			}
		}
		for k, v := range path {
			if v == 0 {
				continue
			}
			if k > 0 && k < len(path)-1 && path[k-1] > 0 && path[k+1] > 0 {
				sub := []int{path[k-1], v, path[k+1]}
				slices.Sort(sub)
				v = sub[1]
			}
			dx := k - last
			if last >= 0 && float64(dx)*p.mm < 1.65 {
				for j := 1; j < dx; j++ {
					dot(float64(x-rx+last+j)+.5, float64(prev)+.5+float64(j*(v-prev))/float64(dx), .18/p.mm, dark)
				}
			}
			dot(float64(x-rx+k)+.5, float64(v)+.5, math.Max(1.4, .2/p.mm), dark)
			last, prev = k, v
		}
	}
	if p.w == 1562 && p.h == 2250 && opt.Long == 240 && opt.Merge == 3 {
		// 两种层厚交界处细小的金色花蕊加宽白色承托，让下层有足够的成形宽度。
		if opt.Depth != 0 {
			for _, anchor := range g.Anchors {
				x, y := anchor[0]*sx, anchor[1]*sy
				if p.colors[int(y)*p.w+int(x)] == b.gold {
					dot(x, y, anchor[2]/p.mm, b.gold)
				}
			}
		}
		switch opt.Depth {
		case 5:
			p.pressMarks(g.Press5)
		case 10:
			p.pressMarks(g.Press10)
		}
	}
	if (opt.RemoveBlush || opt.EvenSkin) && opt.Depth != 0 {
		p.matchCheeks(g.Cheeks)
		if opt.EvenSkin {
			p.evenFaces(g, src)
		}
	}
}
