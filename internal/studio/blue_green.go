package studio

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"math"
	"strings"
)

// 复用已求出的前十层，只更换人物最上方六个 0.08 mm 薄层。
// 按材料序列匹配，不能依赖某次导出时临时分配的配方编号。
const boostBase = "WWYMKWWWWW"

// 二倍原稿按试切时的两次盒式取样舍入，避免在浅色发束中跨过色阶阈值。
// 仅替换用于判定高光的参考图，初次求解与轮廓仍使用原始网格。
func sampleBoostReference(dst []uint32, im image.Image) {
	r := im.Bounds()
	avg := func(a, b uint32) uint32 { return (a | b) - (((a ^ b) & 0xfefefe) >> 1) }
	pixel := func(x, y int) uint32 {
		c, g, b, a := im.At(x, y).RGBA()
		white := 255 - a>>8
		return (c>>8+white)<<16 | (g>>8+white)<<8 | (b>>8 + white)
	}
	i := 0
	for y := r.Min.Y; y < r.Max.Y; y += 2 {
		for x := r.Min.X; x < r.Max.X; x += 2 {
			dst[i] = avg(avg(pixel(x, y), pixel(x+1, y)), avg(pixel(x, y+1), pixel(x+1, y+1)))
			i++
		}
	}
}

func (p *painter) boostBlueGreen(ctx context.Context, src []uint32, hints []hint, portrait *portraitMap, b swatchBook, o printStyle) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.Layout != 2 {
		return p.boostCoolPatches(ctx, src, hints, portrait, b, o)
	}
	var layouts [][]hairGuide
	data, err := assets.ReadFile("recipes/hair.json")
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &layouts); err != nil {
		return err
	}
	var hair [][2]float64
	if len(layouts) >= 2 {
		for _, g := range layouts[1] {
			if g.Tone == "jade" {
				hair = g.Area
				break
			}
		}
	}
	if len(hair) < 3 {
		return errors.New("缺少三阳开泰绿发分区")
	}
	robe := [][2]float64{{278, 523}, {306, 460}, {350, 417}, {430, 391}, {500, 423}, {554, 492}, {576, 652}, {575, 738}, {530, 718}, {498, 724}, {465, 797}, {340, 794}, {309, 774}, {264, 726}, {215, 742}, {280, 644}, {336, 587}}
	// 先按原图颜色收窄版式，再向边界外扩约半条挤出线。脸、五官、金色与其他高度不参与。
	w, h := p.w, p.h
	region := make([]byte, len(src))
	radius := max(1, int(math.Round(.21/p.mm)))
	for i, c := range src {
		if i%32768 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		r, g, bl := int(c>>16), int(c>>8&255), int(c&255)
		x, y := i%w, i/w
		u, v := (float64(x)+.5)*590/float64(w), (float64(y)+.5)*850/float64(h)
		a, d := (u-417)/64, (v-492)/58
		var kind byte
		switch {
		case g >= r+5 && g >= bl-5 && insideFace(hair, u, v):
			kind = 1
		case bl > r+12 && bl > g+5 && a*a+d*d >= 1 && insideFace(robe, u, v):
			kind = 2
		default:
			continue
		}
		for yy := max(0, y-radius); yy <= min(h-1, y+radius); yy++ {
			for xx := max(0, x-radius); xx <= min(w-1, x+radius); xx++ {
				region[yy*w+xx] = kind
			}
		}
	}
	// 在原始分色上判断所有条件，避免新配方被下一条规则再次改色。
	replacements := map[string]string{
		"WYCYCW": "WWWYCW", "WYCYKW": "WWCYKW", "WWCYKW": "WWCYKW",
		"WWMMCW": "WCCMCW", "WKCCCW": "MCCCCW", "WWMCWW": "WCMCWW",
		"WWWMCK": "WCCMCK", "WWMMCK": "WCCMCK", "WWMCWK": "MCCCWK",
		"WWMCKK": "WCMCKK", "WCMWWK": "MKCMKW", "WWMCCC": "WWMCCC",
	}
	targets := make(map[string]int)
	for _, suffix := range []string{"WWWYCW", "WWCYKW", "WCCCYW", "WCCMCW", "MCCCCW", "WCMCWW", "WCCMCK", "MCCCWK", "WCMCKK", "MKCMKW", "WWWMMC"} {
		ids := p.hairInks(o, b, hairStyle{shades: suffix})
		if len(ids) == 1 {
			targets[suffix] = ids[0]
		}
	}
	// 各配方分开清除狭缝和孤点，保留连续的高光与衣褶。
	groups := make(map[string][]int)
	for i, k := range p.colors {
		if region[i] == 0 || hints[i]&(eye|mouth) != 0 {
			continue
		}
		ink := p.inks[k]
		if ink.zone != 1 || !strings.HasPrefix(ink.colors, boostBase) {
			continue
		}
		key := ink.colors[len(boostBase):]
		next, ok := replacements[key]
		if !ok || (region[i] == 1) != (key == "WYCYCW" || key == "WYCYKW" || key == "WWCYKW") {
			continue
		}
		if id := targets[next]; id != 0 {
			p.colors[i] = id
		}
		groups[key] = append(groups[key], i)
	}
	// 分区内按柔化后的原稿明暗和色相细分。面积门槛折算为实际打印面积。
	type variant struct {
		from, to string
		minArea  float64
		match    func(Vec) bool
	}
	// 先保留成片的暖绿反光，再单独处理更冷和更亮的发丝。
	glint := func(v Vec) bool { return v[0] > 80 && v[2] > 11.7 && v[1] < -17 }
	cool := func(v Vec) bool { return v[0] > 79.5 && v[2] < 8.7 && v[1] < -18 }
	warm := func(v Vec) bool { return v[0] > 79 && v[2] > 10.6 && v[1] < -18 }
	rules := []variant{
		{"WYCYKW", "WCCCYW", 1.02, glint}, {"WWCYKW", "WCCCYW", 1.02, glint},
		{"WYCYKW", "WWWYCW", .63, cool}, {"WWCYKW", "WWWYCW", .63, cool},
		{"WYCYKW", "WCCCYW", .82, warm}, {"WWCYKW", "WCCCYW", .82, warm},
		{"WWWMCK", "WWWMMC", .57, func(v Vec) bool { return v[0] > 43 && v[2] < -41 }},
		{"WWMCWK", "WWWMMC", .57, func(v Vec) bool { return v[0] < 54 && v[2] < -34 }},
		{"WWMCCC", "WWWMMC", .62, func(v Vec) bool { return v[0] < 53 }},
		{"WWMMCW", "MCCCCW", 1.02, func(v Vec) bool { return v[0] > 72 && v[2] < -29 }},
	}
	smooth := localTones(src, w, .24/p.mm)
	for _, rule := range rules {
		if err := ctx.Err(); err != nil {
			return err
		}
		points, id := groups[rule.from], targets[rule.to]
		if len(points) == 0 || id == 0 {
			continue
		}
		mask := make([]bool, len(src))
		for _, i := range points {
			mask[i] = rule.match(smooth(i))
		}
		minCount := int(math.Round(rule.minArea / (p.mm * p.mm)))
		p.fillToneBands(points, mask, radius, minCount, id)
	}
	return ctx.Err()
}

// 只在需要二次判定的色块附近计算可分离高斯滤波。
func localTones(src []uint32, w int, sigma float64) func(int) Vec {
	radius := int(math.Round(4 * sigma))
	weights := make([]float64, 2*radius+1)
	sum := 0.
	for j := range weights {
		x := float64(j-radius) / sigma
		weights[j] = math.Exp(-x * x / 2)
		sum += weights[j]
	}
	for j := range weights {
		weights[j] /= sum
	}
	rows := make(map[int]Vec)
	return func(i int) Vec {
		var v Vec
		for j, s := range weights {
			n := min(len(src)/w-1, max(0, i/w+j-radius))*w + i%w
			row, ok := rows[n]
			if !ok {
				for k, t := range weights {
					m := n - n%w + min(w-1, max(0, n%w+k-radius))
					q := boostLab(src[m])
					for c := range q {
						row[c] += t * q[c]
					}
				}
				rows[n] = row
			}
			for c := range row {
				v[c] += s * row[c]
			}
		}
		return v
	}
}

// 高光阈值来自试切时的 D65 转换矩阵。此处保留相同系数，其他流程沿用 lab。
func boostLab(c uint32) Vec {
	rgb := rgbLinear(c)
	r, g, b := rgb[0], rgb[1], rgb[2]
	x := curve((.412453*r + .35758*g + .180423*b) / .95047)
	y := curve(.212671*r + .71516*g + .072169*b)
	z := curve((.019334*r + .119193*g + .950227*b) / 1.08883)
	return Vec{116*y - 16, 500 * (x - y), 200 * (y - z)}
}

// 开运算去除细碎色点，闭运算补齐窄缝。写回前再次约束到原来的色块。
func (p *painter) fillToneBands(points []int, mask []bool, radius, minCount, id int) {
	w, h := p.w, p.h
	tmp := make([]bool, len(mask))
	x0, y0, x1, y1 := w, h, 0, 0
	for _, i := range points {
		x0 = min(x0, i%w)
		x1 = max(x1, i%w)
		y0 = min(y0, i/w)
		y1 = max(y1, i/w)
	}
	for _, expand := range []bool{false, true, true, false} {
		for range radius {
			for y := max(1, y0-radius); y <= min(h-2, y1+radius); y++ {
				for x := max(1, x0-radius); x <= min(w-2, x1+radius); x++ {
					i := y*w + x
					if expand {
						tmp[i] = mask[i] || mask[i-1] || mask[i+1] || mask[i-w] || mask[i+w]
					} else {
						tmp[i] = mask[i] && mask[i-1] && mask[i+1] && mask[i-w] && mask[i+w]
					}
				}
			}
			mask, tmp = tmp, mask
		}
	}
	clear(tmp)
	for _, i := range points {
		tmp[i] = mask[i] && i >= w && i < len(mask)-w && i%w > 0 && i%w < w-1
	}
	var q []int
	for _, i := range points {
		if !tmp[i] {
			continue
		}
		q = append(q[:0], i)
		tmp[i] = false
		for j := 0; j < len(q); j++ {
			n := q[j]
			for _, k := range [...]int{n - w, n + w, n - 1, n + 1} {
				if tmp[k] {
					q = append(q, k)
					tmp[k] = false
				}
			}
		}
		if len(q) >= minCount {
			for _, k := range q {
				p.colors[k] = id
			}
		}
	}
}
