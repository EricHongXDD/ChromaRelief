package studio

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
)

// 以打印尺寸确定采样密度，直接对原图做面积采样，避免多次插值吃掉金色细边。
func samplePicture(src image.Image, w, h int) []uint32 {
	r := src.Bounds()
	im, ok := src.(*image.RGBA)
	if !ok {
		im = image.NewRGBA(r)
		draw.Draw(im, r, src, r.Min, draw.Src)
	}
	a := make([]uint32, w*h)
	for y := 0; y < h; y++ {
		lo := y * r.Dy() / h
		hi := max(lo+1, (y+1)*r.Dy()/h)
		for x := 0; x < w; x++ {
			l := x * r.Dx() / w
			right := max(l+1, (x+1)*r.Dx()/w)
			var red, g, b int
			for j := lo; j < hi; j++ {
				row := im.Pix[j*im.Stride:]
				for k := 4 * l; k < right*4; k += 4 {
					v := int(255 - row[k+3])
					red += int(row[k]) + v
					g += int(row[k+1]) + v
					b += int(row[k+2]) + v
				}
			}
			n := (right - l) * (hi - lo)
			a[y*w+x] = uint32((red+n/2)/n)<<16 | uint32((g+n/2)/n)<<8 | uint32((b+n/2)/n)
		}
	}
	return a
}

// 将相邻色阶平滑到可打印尺度，同时减少跨越明暗分界的串色。
func softenPicture(a []uint32, w int, mm float64) []uint32 {
	radius := max(1, int(math.Round(.23/mm)))
	h := len(a) / w
	out := slices.Clone(a)
	var weights [768]int
	for i := range weights {
		weights[i] = int(256 * math.Exp(-float64(i*i)/(2*64*64)))
	}
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	for y := radius; y < h-radius; y++ {
		for x := radius; x < w-radius; x++ {
			i := y*w + x
			c := a[i]
			r, g, b := int(c>>16), int(c>>8&255), int(c&255)
			sum, rr, gg, bb := 0, 0, 0, 0
			for v := -radius; v <= radius; v++ {
				for u := -radius; u <= radius; u++ {
					k := a[i+v*w+u]
					t, s, l := int(k>>16), int(k>>8&255), int(k&255)
					weight := weights[abs(t-r)+abs(s-g)+abs(l-b)]
					sum += weight
					rr += weight * t
					gg += weight * s
					bb += weight * l
				}
			}
			out[i] = uint32((rr+sum/2)/sum)<<16 | uint32((gg+sum/2)/sum)<<8 | uint32((bb+sum/2)/sum)
		}
	}
	return out
}

// 版式提示只限定重点保护的范围，区域边界仍从图像颜色和连通性计算。
// 不在用户通用图片上套用两幅年画的面部位置。
func layoutHint(layout int, x, y float64, h hint) (face, hair, banner, back bool) {
	ellipse := func(a, b, w, h float64) bool { u, v := (x-a)/w, (y-b)/h; return u*u+v*v < 1 }
	banner = y > .907 && x > .19 && x < .81
	if layout == 3 {
		return false, h&noGold != 0, banner, y < .07 || x < .075 || x > .925 || y > .91
	}
	if layout == 0 {
		return false, false, false, false
	}
	back = h&figure == 0 || x < .04 || x > .96 || y > .90 || y > .86 && (x < .145 || x > .855)
	if layout == 1 {
		face = ellipse(.611, .179, .083, .053) || ellipse(.291, .497, .10, .063) || ellipse(.755, .464, .108, .058)
	} else {
		face = ellipse(.56, .174, .079, .058) || ellipse(.326, .383, .104, .065) || ellipse(.712, .584, .103, .061) || ellipse(.698, .73, .072, .034)
	}
	return face, h&noGold != 0, banner, back
}

// 用外部背景作种子，沿暗红色区域延伸到真实边界。粗选区域只提供种子；
// 人物内部不连通的同色褶皱仍留在等高的叠色面上。
func findBackdrop(src []uint32, w, h int, hints []hint) []bool {
	bg := make([]bool, len(src))
	var wave []int
	eligible := func(i int) bool {
		c := src[i]
		r, g, l := int(c>>16), int(c>>8&255), int(c&255)
		return hints[i]&(mouth|eye|lamp|plaque) == 0 && r < 183 && g < 68 && l < 92 && r > g*2 && r*10 > l*15
	}
	for i := range hints {
		if hints[i]&figure == 0 && eligible(i) {
			wave = append(wave, i)
			bg[i] = true
		}
	}
	add := func(i int) {
		if !bg[i] && eligible(i) {
			wave = append(wave, i)
			bg[i] = true
		}
	}
	for j := 0; j < len(wave); j++ {
		i := wave[j]
		if i%w > 0 {
			add(i - 1)
		}
		if i%w < w-1 {
			add(i + 1)
		}
		if i >= w {
			add(i - w)
		}
		if i+w < w*h {
			add(i + w)
		}
	}
	return bg
}

func classifyPicture(ctx context.Context, src []uint32, w, h int, mm float64, b swatchBook, o printStyle, hints []hint) (painter, error) {
	p := painter{w: w, h: h, mm: mm, inks: b.inks, colors: make([]int, len(src)), special: make([]byte, len(src))}
	p.stats.Pixels = len(src)
	var bg []bool
	if o.Layout == 1 || o.Layout == 2 {
		bg = findBackdrop(src, w, h, hints)
	}
	// 同一颜色的最优配方结果复用。按亮度和色相共同选色，避免灰阶吞掉浅色五官。
	cache := make(map[uint32]int, 1<<16)
	match := func(c uint32) int {
		key := c & 0xfcfcfc
		if o.Depth != 0 && c>>16 > 192 && c>>8&255 > 160 && c&255 > 155 {
			key = c & 0xfefefe
		}
		if best, ok := cache[key]; ok {
			return best
		}
		q := lab(key | 0x010101)
		best, dist := b.outline, math.Inf(1)
		for _, idx := range b.paint {
			r := b.inks[idx].lab
			dl := q[0] - r[0]
			d := sqDist(r, q) + dl*dl*.82
			if o.Depth != 0 {
				d = printCost(q, r, dist)
			}
			if d < dist {
				best, dist = idx, d
			}
		}
		cache[key] = best
		return best
	}
	for y := 0; y < h; y++ {
		if err := ctx.Err(); err != nil {
			return p, err
		}
		for x := 0; x < w; x++ {
			i := y*w + x
			c := src[i]
			u, v := (float64(x)+.5)/float64(w), (float64(y)+.5)/float64(h)
			face, hair, banner, back := layoutHint(o.Layout, u, v, hints[i])
			if bg != nil && bg[i] && !face {
				p.colors[i] = b.bg
				continue
			}
			if face || hints[i]&(eye|mouth) != 0 {
				p.special[i] = 1
			}
			r, g, l := int(c>>16), int(c>>8&255), int(c&255)
			// 保护红铜色发丝和肤色，仅将明亮、偏黄的暖色切成纯金浮雕。
			gold := r > 168 && g > 108 && g-l > 61 && r-l > 97 && r+7 >= g && g*100 > r*61
			if o.Layout != 0 {
				if (o.Layout == 1 || o.Layout == 2) && back && r > g && r > l && g < 110 && l < 125 {
					if r >= 182 || r > 155 && g > 52 || hints[i]&(lamp|plaque) != 0 {
						p.colors[i] = b.red
					} else {
						p.colors[i] = b.bg
					}
					continue
				}
				if !face && (o.Layout == 3 && r < 149 && g < 54 && l < 83 && r*10 > max(g, l)*15 || back && (max(r, g, l) < 77 || r < 185 && g < 57 && l < 76)) {
					p.colors[i] = b.bg
					continue
				}
				if !face && (gold || back && r > 187 && g > 145 && g-l > 32) && !hair {
					p.colors[i] = b.letter
					if hints[i]&coin != 0 {
						// 大福字外圈与内侧笔画错开高度。
						cx, cy, rx, ry := .30, .182, .179, .127
						if o.Layout == 2 {
							cx, cy, rx, ry = .277, .156, .164, .113
						}
						d := (u-cx)*(u-cx)/(rx*rx) + (v-cy)*(v-cy)/(ry*ry)
						if d > .64 {
							p.colors[i] = b.gold
						}
					}
					if banner {
						p.special[i] = 1
					}
					continue
				}
				if !face && (back || banner) && r >= 145 && max(g, l) < 110 && r > 2*max(g, l) {
					p.colors[i] = b.red
					continue
				}
			} else if gold && hints[i]&noGold == 0 {
				p.colors[i] = b.letter
				continue
			}
			p.colors[i] = match(c)
		}
	}
	return p, nil
}

// 全画幅与局部重算共用同一套可打印尺度与色块合并流程。
func preparePaint(ctx context.Context, img []uint32, w, h int, mm float64, b swatchBook, o printStyle, hints []hint) (painter, error) {
	paint, err := classifyPicture(ctx, img, w, h, mm, b, o, hints)
	if err != nil {
		return paint, err
	}
	paint.refined = o.Depth != 0
	paint.expression(img, hints, b)
	if err := ctx.Err(); err != nil {
		return paint, err
	}
	paint.modeFilter(2)
	paint.harmonize(o.Merge)
	paint.polish(2)
	paint.islands(o.Merge)
	if err := ctx.Err(); err != nil {
		return paint, err
	}
	if paint.refined {
		paint.simplifyPatches(img, b, o.Merge)
	}
	paint.polish(1)
	paint.islands(o.Merge * .65)
	return paint, ctx.Err()
}

func artwork(ctx context.Context, im image.Image, o printStyle) (PrintPlan, error) {
	var p PrintPlan
	if err := o.check(); err != nil {
		return p, err
	}
	if err := ctx.Err(); err != nil {
		return p, err
	}
	if im == nil {
		return p, errors.New("请选择需要建模的图片")
	}
	r := im.Bounds()
	if r.Empty() {
		return p, errors.New("原图是空的")
	}
	if (o.Layout == 1 || o.Layout == 2) && math.Abs(float64(r.Dx())/float64(r.Dy())-3124./4500) > .005 {
		return p, errors.New("年画模板适配 3124 × 4500 等比竖图，请改用通用版式")
	}
	span := max(r.Dx(), r.Dy())
	n := min(int(math.Round(o.Long/o.Grain)), 2520)
	w, h := max(1, (n*r.Dx()+span/2)/span), max(1, (n*r.Dy()+span/2)/span)
	mm := o.Long / float64(n)
	if float64(min(w, h))*mm < 10 {
		return p, errors.New("短边至少需要 10 mm，请加大长边或更换宽高比")
	}
	if float64(min(w, h))*mm > 168 || w*h > 4700000 {
		return p, errors.New("请缩小长边，给擦料塔留出空间")
	}
	var b swatchBook
	raw := samplePicture(im, w, h)
	img := softenPicture(raw, w, mm)
	hints := guideMap(o.Layout, w, h)
	if o.Depth != 0 {
		var e error
		b, e = o.adaptiveBook(ctx, img, hints)
		if e != nil {
			return p, e
		}
	} else {
		// 旧版未指定层数的请求保留原配方，避免重新导出旧项目时变色。
		b = o.book()
	}
	var portrait *portraitMap
	if o.usePortraits() {
		m, e := findPortraits(ctx, img, w, h)
		if ctx.Err() != nil {
			return p, ctx.Err()
		}
		if e != nil {
			portrait = &portraitMap{w: w, h: h, warning: e.Error()}
		} else {
			portrait = m
		}
	}
	paint, err := preparePaint(ctx, img, w, h, mm, b, o, hints)
	if err != nil {
		return p, err
	}
	if o.Layout == 1 || o.Layout == 2 {
		paint.levelDecorations(b, hints)
	}
	if err := ctx.Err(); err != nil {
		return p, err
	}
	paint.restoreFine(o.Layout, img, b, o)
	if o.CleanHair && o.Depth != 0 && (o.Layout == 1 || o.Layout == 2) {
		if err := paint.refineHair(ctx, img, b, o); err != nil {
			return p, err
		}
		b.inks = paint.inks
	}
	if portrait != nil && len(portrait.people) > 0 {
		if e := paint.optimizePortraits(ctx, portrait, img, b, o); e != nil {
			return p, e
		}
		b.inks = paint.inks
	}
	if o.ColorStrategy == "protect" && o.Depth != 0 {
		if err := paint.protectColor(ctx, raw, hints, portrait, b, o); err != nil {
			return p, err
		}
		b.inks = paint.inks
	} else if o.Depth == 10 && (o.ColorStrategy == "jade" || o.ColorStrategy == "" && o.BoostBlueGreen) {
		if o.Layout == 2 && r.Dx() == 2*w && r.Dy() == 2*h {
			sampleBoostReference(raw, im)
		}
		if err := paint.boostBlueGreen(ctx, raw, hints, portrait, b, o); err != nil {
			return p, err
		}
		b.inks = paint.inks
	}
	paint.stats.Islands = 0
	paint.islands(0)
	for _, v := range paint.colors {
		if v == 0 {
			return p, errors.New("存在未分配的像素")
		}
	}
	a := &engraving{portrait: portrait, order: paletteOrder, materials: officialSet, inks: b.inks, col: paint.colors, stats: paint.stats}
	a.evenSkin = o.EvenSkin && o.Depth != 0 && (o.Layout == 1 || o.Layout == 2)
	// 仅对实测走线对应的整幅版式调整面层和窄区，其他尺寸和等比例裁样的边界不同。
	tested := a.evenSkin && o.Long == 240 && o.Merge == 3 && w == 1562 && h == 2250
	a.fineFaceFill = tested && o.Layout == 1
	if tested && o.CleanHair {
		a.hairLayout = o.Layout
	}
	a.title = []string{"彩绘浮雕", "福运盈门", "三阳开泰", "红金浮雕"}[o.Layout]
	p = PrintPlan{W: w, H: h, Long: o.Long, Base: 2, Height: .08, Steps: b.steps[2:], Layers: o.depth(), Preview: make([]byte, w*h*3), art: a}
	last := 0
	for i, j := range a.col {
		ink := a.inks[j]
		last = max(last, len(ink.colors))
		p.Preview[3*i] = byte(ink.rgb >> 16)
		p.Preview[3*i+1] = byte(ink.rgb >> 8)
		p.Preview[3*i+2] = byte(ink.rgb)
	}
	p.Steps = p.Steps[:last-2]
	a.stats.Long = p.Long
	a.stats.Short = p.short()
	a.stats.Area = a.stats.Long * a.stats.Short
	a.stats.Count = last
	if err := a.trace(&p); err != nil {
		return p, err
	}
	if err := ctx.Err(); err != nil {
		return p, err
	}
	return p, p.validate()
}

func mapPicture(p PrintPlan) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, p.W, p.H))
	for i := range p.art.col {
		v := p.Preview[i*3:]
		out.SetNRGBA(i%p.W, i/p.W, color.NRGBA{v[0], v[1], v[2], 255})
	}
	return out
}
