package studio

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
)

// 区域只给出搜索边界。用原稿颜色、人物高度和五官保护区进一步收窄，防止把金饰、眼睛和手指当成发丝。
type hairGuide struct {
	Name, Tone string
	Area       [][2]float64
}

type hairStyle struct {
	shades          string
	merge, minGlint float64
}

// 邻近的亮度阶梯优先共用叠层，尤其是青、黄或品红在交界处错开时容易显色的薄层。
// 字母仅指定用料顺序，实际色度始终用本次载入的五卷光学档案计算。
func hairTones(kind string, depth int) hairStyle {
	style := hairStyle{merge: 1}
	switch kind {
	case "jade":
		style.shades = "W YCYWW YCYCW YCYKW YCWK YCWKK YCKK YCKKK KKKKK"
		if depth == 10 {
			style.shades += " YCKKKK"
		}
	case "honey":
		style.shades = "W YYYWW MYYW MYMYY MMYMY MMMYK MMYKK MYKKK"
		if depth == 10 {
			style.shades += " MWWYYW"
		} else {
			style.shades += " MYYYW"
		}
	case "blue":
		// 深蓝发束让相邻色阶共用青色底层，减少细缝露出品红。分开保留亮蓝和蓝灰过渡。
		style.shades = "W CKWWW CMCWW MCWKW MCCKW MCKWK MCCWK"
		if depth == 10 {
			style.shades += " MMC MCCK CCCKK MCCKK MCCKKK MCKKKK MCCMWK"
		} else {
			style.shades += " CKCMC CCCKK MCCKK MCKKK"
		}
		style.shades += " CMKWW CMWWK CMKWK"
	case "pearl":
		style.merge = .80
		if depth == 5 {
			// 仅对五层浅色发丝，把不足一条短挤出线的小白点接入相邻高光带。
			style.minGlint = .36
		}
		style.shades = "W MYWWW MYWW MYKWW YMKW MMYKW MWWK MMKWK MWKKK"
		if depth == 10 {
			style.shades += " KMYWWW KMYWWWW MMYKWW MMYWWW"
		}
	case "snow":
		style.shades = "W CMWWW MYWWW MYKWW MMYKW MKWWW CMWWK MKWKK MWKKK"
		if depth == 10 {
			style.shades += " KMYWWW KMYWWWW MKKWWW MMYKWW"
		}
	}
	return style
}

func hairSource(kind string, c uint32) bool {
	r, g, b := int(c>>16), int(c>>8&255), int(c&255)
	switch kind {
	case "jade":
		return g+7 >= r && g >= b-6 && g > 34 && ((g-r)+(g-b) > 8 || g > 200) || g > 220 && g >= r-3 && b > 195
	case "honey":
		return r > 95 && r+1 >= g && g > b+30 && g*5 > 2*r && r > b+50
	case "blue":
		return b > r+7 && b > g+2 && b < g+130 && g < r+92
	case "pearl", "snow":
		// 排除指尖和脸侧暖肤色、红绳、金饰与耳坠。
		return r+g+b > 294 && r < g+78 && g <= b+12 && r+24 >= b && b <= g+65 && !(r > g+21 && g > b+3)
	}
	return false
}

func (p *painter) hairInks(o printStyle, b swatchBook, style hairStyle) []int {
	base := o.colorSupport()
	var ids []int
	for _, suffix := range strings.Fields(style.shades) {
		if len(suffix) > o.Depth || strings.Trim(suffix, "CMYKW") != "" {
			continue
		}
		seq := base + strings.Repeat("W", o.Depth-len(suffix)) + suffix
		id := slices.IndexFunc(p.inks, func(c finish) bool { return c.colors == seq && c.zone == 1 })
		if id < 0 {
			if len(p.inks) >= 256 {
				continue
			}
			rgb := o.reflectance(b.steps, seq)
			id = len(p.inks)
			p.inks = append(p.inks, finish{colors: seq, rgb: rgb, lab: lab(rgb), zone: 1})
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (p *painter) refineHair(ctx context.Context, src []uint32, b swatchBook, o printStyle) error {
	var guides [][]hairGuide
	var layouts []artworkGuide
	h, err := assets.ReadFile("recipes/hair.json")
	if err != nil {
		return err
	}
	f, err := assets.ReadFile("recipes/guides.json")
	if err != nil {
		return err
	}
	j := o.Layout - 1
	if json.Unmarshal(h, &guides) != nil || json.Unmarshal(f, &layouts) != nil || j < 0 || j >= len(guides) || j >= len(layouts) || len(src) != len(p.colors) {
		return errors.New("缺少发丝区域或原画尺寸不匹配")
	}
	for _, g := range guides[j] {
		if err := ctx.Err(); err != nil {
			return err
		}
		style := hairTones(g.Tone, o.Depth)
		ids := p.hairInks(o, b, style)
		if len(ids) < 2 {
			continue
		}
		p.hairPatch(g, layouts[j], style, ids, src, o.Merge)
	}
	return nil
}

// 保持既有矢量化前的连通轮廓。原始发束与高光整体换配方，不能逐点替换后在发梢留下细缝。
func (p *painter) hairPatch(g hairGuide, guides artworkGuide, style hairStyle, ids []int, src []uint32, merge float64) {
	if len(g.Area) < 3 {
		return
	}
	var box image.Rectangle
	sx, sy := float64(p.w)/590, float64(p.h)/850
	for _, q := range g.Area {
		x, y := int(q[0]*sx), int(q[1]*sy)
		box = box.Union(image.Rect(x, y, x+1, y+1))
	}
	box = box.Inset(-int(math.Ceil(1.2 / p.mm))).Intersect(image.Rect(0, 0, p.w, p.h))
	if box.Empty() {
		return
	}
	w, h := box.Dx(), box.Dy()
	absolute := func(n int) int { return (box.Min.Y+n/w)*p.w + box.Min.X + n%w }
	const (
		outside byte = iota
		inside
		matched
		guard
	)
	mask := make([]byte, w*h)
	for n := range mask {
		i := absolute(n)
		a := p.inks[p.colors[i]]
		if p.special[i] == 2 || a.zone != 1 || len(a.colors) != len(p.inks[ids[0]].colors) {
			mask[n] = guard
			continue
		}
		x, y := (float64(i%p.w)+.5)/sx, (float64(i/p.w)+.5)/sy
		for _, q := range guides.Faces {
			if insideFace(q, x, y) {
				mask[n] = guard
				break
			}
		}
		if mask[n] == guard || !insideFace(g.Area, x, y) {
			continue
		}
		mask[n] = inside
		if hairSource(g.Tone, src[i]) {
			mask[n] = matched
		}
	}
	seen := make([]bool, len(mask))
	out := make([]int, len(mask))
	near := [4]int{-1, 1, -w, w}
	var q []int
	// 一条发束的主体用原图亮度确定，局部暗边与细高光更多地保留旧版强调过的对比。
	for seed, m := range mask {
		if m != matched || seen[seed] {
			continue
		}
		a := p.colors[absolute(seed)]
		q = append(q[:0], seed)
		seen[seed] = true
		var sum Vec
		var covered, valid int
		frozen := false
		x0, y0, x1, y1 := w, h, 0, 0
		for head := 0; head < len(q); head++ {
			n := q[head]
			x, y := n%w, n/w
			x0, y0, x1, y1 = min(x, x0), min(y, y0), max(x, x1), max(y, y1)
			if mask[n] == guard {
				frozen = true
			}
			if mask[n] >= inside {
				covered++
			}
			if mask[n] == matched {
				c := lab(src[absolute(n)])
				for k := range sum {
					sum[k] += c[k]
				}
				valid++
			}
			if x == 0 || x == w-1 || y == 0 || y == h-1 {
				frozen = true
				continue
			}
			for _, d := range near {
				nb := n + d
				if seen[nb] || p.colors[absolute(nb)] != a {
					continue
				}
				seen[nb] = true
				q = append(q, nb)
			}
		}
		if frozen || covered != len(q) || 100*valid < 60*len(q) {
			continue
		}
		span := float64(max(x1-x0+1, y1-y0+1)) * p.mm
		area := float64(len(q)) * p.mm * p.mm
		thin := span > 1.1 && area < .62*span
		factor := .20
		if thin {
			factor = .52
		}
		for k := range sum {
			sum[k] = (1-factor)*sum[k]/float64(valid) + factor*p.inks[a].lab[k]
		}
		best, cost := a, math.Inf(1)
		for _, id := range ids {
			t := p.inks[id].lab
			d := de00sq(sum, t) + .18*math.Pow(sum[0]-t[0], 2)
			if d < cost {
				best, cost = id, d
			}
		}
		if cost > 23*23 {
			continue
		}
		for _, n := range q {
			out[n] = best
		}
	}
	p.joinHair(out, w, src, absolute, merge*style.merge, style.minGlint)
	for n, b := range out {
		if b == 0 {
			continue
		}
		i := absolute(n)
		if p.colors[i] != b {
			p.colors[i] = b
			p.stats.Recolored++
		}
	}
}

// 只合并封闭在其他发色里的小点。细长的轮廓和有连续走向的反光不按小点处理。
func (p *painter) joinHair(out []int, w int, src []uint32, absolute func(int) int, strength, minGlint float64) {
	if strength <= 0 {
		return
	}
	seen := make([]bool, len(out))
	count := make([]int, len(p.inks))
	near := [4]int{-1, 1, -w, w}
	var q, around []int
	for start, a := range out {
		if a == 0 || seen[start] {
			continue
		}
		q = append(q[:0], start)
		seen[start] = true
		around = around[:0]
		x0, y0, x1, y1 := w, len(out), 0, 0
		for head := 0; head < len(q); head++ {
			i := q[head]
			x, y := i%w, i/w
			x0, y0, x1, y1 = min(x, x0), min(y, y0), max(x, x1), max(y, y1)
			for _, d := range near {
				z := i + d
				v := out[z]
				if v == a {
					if !seen[z] {
						q = append(q, z)
						seen[z] = true
					}
				} else {
					if count[v] == 0 {
						around = append(around, v)
					}
					count[v]++
				}
			}
		}
		span := float64(max(x1-x0+1, y1-y0+1)) * p.mm
		area := float64(len(q)) * p.mm * p.mm
		best, score := a, 0.
		edge := count[0]
		for _, k := range around {
			if k != 0 {
				d := math.Sqrt(de00sq(p.inks[a].lab, p.inks[k].lab))
				f := float64(count[k]) / (d + 10)
				if f > score {
					best, score = k, f
				}
			}
			count[k] = 0
		}
		// 极小的亮面可贴合接触最长的相近浅色。允许读取边界另一侧的配方，仍只修改发区内原色块。
		if minGlint > 0 && area < minGlint && span < 1.1 && p.inks[a].lab[0] > 97 {
			light, touch := a, 2
			for _, n := range q {
				for _, d := range near {
					k := out[n+d]
					if k == 0 {
						k = p.colors[absolute(n+d)]
					}
					if k == a || p.inks[k].zone != 1 || p.inks[k].lab[0] < 90 || de00sq(p.inks[a].lab, p.inks[k].lab) > 14*14 {
						continue
					}
					if count[k] == 0 {
						around = append(around, k)
					}
					count[k]++
					if count[k] > touch {
						light, touch = k, count[k]
					}
				}
			}
			for _, k := range around {
				count[k] = 0
			}
			if light != a {
				best, edge = light, 0
			}
		}
		if edge > 0 || area > .54*strength || span > 1.75 || best == a || (p.inks[a].lab[0] > 95 && span > .58 && p.inks[best].lab[0] < 86) {
			continue
		}
		// 取四个方向的三点明度。沿发丝的亮度稳定、横跨发丝的反差明显时，留下这条连续笔触。
		if area >= minGlint && span > .70 && p.strand(q, w, out, src, absolute) {
			continue
		}
		for _, n := range q {
			out[n] = best
		}
		p.stats.Removed++
	}
}

func (p *painter) strand(group []int, w int, out []int, src []uint32, absolute func(int) int) bool {
	var count int
	for _, n := range group {
		x, y := n%w, n/w
		if x < 3 || y < 3 || x >= w-3 || y >= len(out)/w-3 {
			continue
		}
		l := lab(src[absolute(n)])[0]
		for _, axis := range [4][2]int{{2, 3 * w}, {2 * w, 3}, {2*w + 2, 2*w - 2}, {2*w - 2, 2*w + 2}} {
			a, b := axis[0], axis[1]
			if out[n-a] != out[n] || out[n+a] != out[n] {
				continue
			}
			l1, l2 := lab(src[absolute(n-b)])[0], lab(src[absolute(n+b)])[0]
			along := math.Abs(l-lab(src[absolute(n-a)])[0]) + math.Abs(l-lab(src[absolute(n+a)])[0])
			if max(min(l1, l2)-l, l-max(l1, l2)) > 6+.55*along {
				count++
				break
			}
		}
	}
	return count >= 2 && count*10 >= len(group)
}
