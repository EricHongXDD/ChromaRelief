package studio

import (
	"encoding/json"
	"math"
	"slices"
)

// 针对排版和实际切片结果标记的局部修整。两列配方、尺寸和过滤强度都相符才执行。
type pressJoin struct {
	XY       [5]float64
	From, To string
}
type artworkGuide struct {
	Cheeks                       []cheekGuide
	Faces                        [][][2]float64
	Press5, Press10              []pressJoin
	Anchors                      [][3]float64
	Joins                        [][5]float64
	Raised                       [][][2]float64
	Buds                         [][2]float64
	Gleam                        [][3]float64
	Title                        string
	Subject, NoGold              [][][2]float64
	Eyes, Mouths, PureRed, Lamps [][4]float64
	Coin                         [4]float64
}
type hint byte

const (
	figure hint = 1 << iota
	noGold
	eye
	mouth
	coin
	lamp
	plaque
	raisedStroke
)

func guideMap(layout, w, h int) []hint {
	hints := make([]hint, w*h)
	if layout != 1 && layout != 2 {
		return hints
	}
	var designs []artworkGuide
	data, e := assets.ReadFile("recipes/guides.json")
	if e != nil {
		panic(e)
	}
	if e = json.Unmarshal(data, &designs); e != nil {
		panic(e)
	}
	g := designs[layout-1]
	// 设计稿的提示坐标以 590 × 850 为参考，只划分建模待遇，不覆盖原图几何。
	sx, sy := float64(w)/590, float64(h)/850
	fill := func(poly [][2]float64, mask hint) {
		var line []int
		for y := 0; y < h; y++ {
			line = line[:0]
			v := (float64(y) + .5) / sy
			last := poly[len(poly)-1]
			for _, b := range poly {
				if (last[1] > v) != (b[1] > v) {
					x := last[0] + (b[0]-last[0])*(v-last[1])/(b[1]-last[1])
					line = append(line, max(0, min(w, int(math.Round(x*sx)))))
				}
				last = b
			}
			slices.Sort(line)
			for k := 1; k < len(line); k += 2 {
				for x := line[k-1]; x < line[k]; x++ {
					hints[y*w+x] |= mask
				}
			}
		}
	}
	for _, poly := range g.Subject {
		fill(poly, figure)
	}
	for _, poly := range g.NoGold {
		fill(poly, noGold)
	}
	for _, r := range g.PureRed {
		for y := int(r[1] * sy); y < int(r[3]*sy); y++ {
			for x := int(r[0] * sx); x < int(r[2]*sx); x++ {
				hints[y*w+x] &^= figure
			}
		}
	}
	spot := func(center [4]float64, mask hint) {
		a, b, rx, ry := center[0]*sx, center[1]*sy, center[2]*sx, center[3]*sy
		for y := max(0, int(b-ry)); y < min(h, int(b+ry)+1); y++ {
			for x := max(0, int(a-rx)); x < min(w, int(a+rx)+1); x++ {
				u, v := (float64(x)+.5-a)/rx, (float64(y)+.5-b)/ry
				if u*u+v*v < 1 {
					hints[y*w+x] |= mask
				}
			}
		}
	}
	for _, r := range g.Eyes {
		spot(r, eye)
	}
	for _, r := range g.Mouths {
		spot(r, mouth)
	}
	spot(g.Coin, coin)
	for _, poly := range g.Raised {
		fill(poly, raisedStroke)
	}
	fill([][2]float64{{185, 785}, {405, 785}, {405, 831}, {185, 831}}, plaque)
	for _, r := range g.Lamps {
		spot(r, lamp)
	}
	return hints
}

// 用原图的真实暗线、眼白和瞳孔反光建立局部加宽掩模，细节位置由图像提供。
// 避免先混成肤色、再被喷嘴最小宽度吞掉。眼睛内部使用同一高度。
func (p *painter) expression(src []uint32, hints []hint, b swatchBook) {
	lookup := func(code string) int {
		for _, k := range b.paint {
			if len(b.inks[k].colors) >= len(code) && b.inks[k].colors[len(b.inks[k].colors)-len(code):] == code {
				return k
			}
		}
		return b.outline
	}
	dark := lookup("MYMKK")
	lip := lookup("MYMK")
	highlight := lookup("WWWWWW")
	pink := lookup("YMW")
	mask := make([]byte, len(src))
	for i, v := range hints {
		if v&(mouth|eye) == 0 {
			continue
		}
		p.special[i] = 2
		c := src[i]
		r, g, l := int(c>>16), int(c>>8&255), int(c&255)
		if v&mouth != 0 {
			if g < 155 && r-g > 36 || r+g+l < 321 {
				mask[i] = 1
			}
			if !p.refined && r-g >= 48 && g < 212 {
				p.colors[i] = pink
			}
		} else {
			if r+2*g+l < 265 && max(g, l) < 83 && l < r+22 && g < r+25 {
				mask[i] = 2
			}
			if r >= 235 && g >= 230 && l >= 230 {
				mask[i] = 3
			}
			if g < 96 && r > g+42 && r-l > 36 && r < 122 {
				mask[i] = 4
			}
		}
	}
	for i, v := range hints {
		if v&(eye|mouth) == 0 {
			continue
		}
		radius := 1
		if v&mouth > 0 {
			radius = max(1, int(math.Round(.146/p.mm)))
		}
		var hits [5]int
		x, y := i%p.w, i/p.w
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				if dx*dx+dy*dy > radius*radius+1 || x+dx < 0 || x+dx >= p.w || y+dy < 0 || y+dy >= p.h {
					continue
				}
				hits[mask[i+dx+dy*p.w]]++
			}
		}
		if p.refined {
			// 只对真正需要加宽的暗线补偿，眼白和虹膜保留按原画求解的颜色。
			if v&mouth != 0 {
				if hits[1] >= 3 && mask[i] != 1 {
					p.colors[i] = lip
				}
				if hits[1] >= 5 && mask[i] == 1 {
					p.colors[i] = dark
				}
			} else if mask[i] == 3 || hits[3] >= 4 && hits[2] > 0 {
				p.colors[i] = highlight
			} else if hits[2] >= 4 && mask[i] != 2 && mask[i] != 4 {
				p.colors[i] = b.outline
			}
			continue
		}
		if v&mouth != 0 {
			if hits[1] > 0 {
				p.colors[i] = lip
				if hits[1] >= 4 {
					p.colors[i] = dark
				}
			}
		} else if hits[3] >= 3 && hits[2] > 0 || mask[i] == 3 {
			p.colors[i] = highlight
		} else if hits[2] >= 3 {
			p.colors[i] = b.outline
		} else if hits[4] >= 2 {
			p.colors[i] = dark
		}
	}
}
