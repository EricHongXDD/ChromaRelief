package studio

import (
	"context"
	"math"
	"strings"
)

// 保持背景、人物和金饰的物理高度恒定。十层使用原本白色承托占据的 0.40 mm，
// 所有料层仍由切片器在同一套 Z 坐标上打印。基础白料和深红色底也参与光学计算。
func (o printStyle) depth() int {
	if o.Depth == 10 {
		return 10
	}
	return 5
}

func repeatStep(step, n int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = step
	}
	return s
}

type tone struct {
	l, a, b, c float64
}

func perceived(v Vec) tone {
	// 低彩度处的红绿差异对浅色头发和肤色比较显著。
	c2 := v[1]*v[1] + v[2]*v[2]
	a := v[1] * (1 + .42/(1+c2/480))
	return tone{v[0], a, v[2], math.Sqrt(a*a + v[2]*v[2])}
}

func (v tone) loss(u tone) float64 {
	// 求解时分别压缩高彩度区的彩度和色相误差，保留足够的亮度对比。
	// 这是选色的近似代价，切片后的评估另用 CIEDE2000。
	dl, da, db, dc := v.l-u.l, v.a-u.a, v.b-u.b, v.c-u.c
	c := (v.c + u.c) * .5
	sc, sh := 1+.042*c, 1+.016*c
	return .96*dl*dl + dc*dc/(sc*sc) + (da*da+db*db-dc*dc)/(sh*sh)
}

type toneSample struct {
	lab Vec
	t   tone
	n   float64
	d   float64
}

// 从图像直方图挑选主色和有代表性的次色。固定直方图遍历顺序以便每次导出相同的网格。
func samples(src []uint32, hints []hint, layout int) []toneSample {
	bins := make([]struct{ r, g, b, n int }, 1<<15)
	for i, c := range src {
		if (layout == 1 || layout == 2) && hints[i]&figure == 0 {
			continue
		}
		k := (c >> 9 & 0x7c00) | (c >> 6 & 0x3e0) | (c >> 3 & 31)
		n := 1
		if hints[i]&(eye|mouth) != 0 {
			n = 5
		}
		a := &bins[k]
		a.r += int(c>>16) * n
		a.g += int(c>>8&255) * n
		a.b += int(c&255) * n
		a.n += n
	}
	var pool []toneSample
	for _, v := range bins {
		if v.n == 0 {
			continue
		}
		c := uint32((v.r+v.n/2)/v.n)<<16 | uint32((v.g+v.n/2)/v.n)<<8 | uint32((v.b+v.n/2)/v.n)
		pool = append(pool, toneSample{lab(c), perceived(lab(c)), math.Sqrt(float64(v.n)), 1e6})
	}
	var chosen []toneSample
	for range 268 {
		best, rank := -1, 0.
		for i, v := range pool {
			q := v.d * v.n
			if q > rank && v.d > 2.5 {
				best, rank = i, q
			}
		}
		if best < 0 {
			break
		}
		pick := pool[best]
		chosen = append(chosen, pick)
		for i, v := range pool {
			pool[i].d = min(v.d, v.t.loss(pick.t))
		}
	}
	return chosen
}

type mixOption struct {
	lab  Vec
	seq  string
	cost float64
}

func (o printStyle) options(ctx context.Context, b swatchBook, base string) ([]mixOption, error) {
	depth := o.depth()
	var rows []mixOption
	// 五层枚举全部 3125 种。十层优先连续色段以避免相邻细块在太多层重复分色。
	// 仅合并预测颜色完全相同的配方，同色时偏好更多共用白底、较少的材料跳变。
	index := make(map[uint32]int, 8192)
	seq := []byte(base + strings.Repeat("W", depth))
	var visit func(int, int, int, int)
	visit = func(pos, changes, first, count int) {
		if pos == len(seq) {
			cost := 1.05*float64(changes) + .76*float64(len(seq)-first) + .48*float64(count)
			rgb := o.reflectance(b.steps, string(seq))
			if j, ok := index[rgb]; ok {
				if cost < rows[j].cost {
					rows[j].cost = cost
					rows[j].seq = string(seq)
				}
				return
			}
			index[rgb] = len(rows)
			rows = append(rows, mixOption{lab(rgb), string(seq), cost})
			return
		}
		// 前段仅对最暗轮廓和最淡的底色分色，完整五色留在末端。
		allowed := "WKMYC"
		if depth == 10 {
			switch pos - len(base) {
			case 0, 1:
				allowed = "WK"
			case 2:
				allowed = "WK"
			case 3:
				allowed = "WKM"
			case 4:
				allowed = "WKMY"
			}
		}
		for _, k := range []byte(allowed) {
			d, f, c := changes, first, count
			if k != seq[pos-1] {
				d++
			}
			if depth == 10 && d > 4 {
				continue
			}
			if k != 'W' {
				f = min(f, pos)
				c++
			}
			seq[pos] = k
			visit(pos+1, d, f, c)
		}
	}
	visit(len(base), 0, len(seq), 0)
	return rows, ctx.Err()
}

// 人物的承托层要和原有画面一致，发束替换仅作用于顶部薄层。
func (o printStyle) colorSupport() string {
	if o.depth() == 10 {
		return "WWYMKW"
	}
	return "WWYMKWWW"
}

func (o printStyle) adaptiveBook(ctx context.Context, src []uint32, hints []hint) (swatchBook, error) {
	b := swatchBook{inks: []finish{{}}}
	d := o.depth()
	support := o.colorSupport()
	b.steps = append(repeatStep(20, len(support)), repeatStep(8, d)...)
	b.steps = append(b.steps, 20, 20, 20)
	add := func(s string, zone byte) int {
		rgb := o.reflectance(b.steps, s)
		b.inks = append(b.inks, finish{colors: s, rgb: rgb, lab: lab(rgb), zone: zone})
		return len(b.inks) - 1
	}
	b.bg = add("WWYMK", 0)
	if d == 5 {
		b.red = add("WWYMKWYYMK", 3)
	} else {
		b.red = add(support+"YYYYYMK", 3)
	}
	white := support + strings.Repeat("W", d)
	b.gold = add(white+"GG", 3)
	b.letter = add(white+"GGG", 2)
	use := func(s string) int {
		for _, j := range b.paint {
			if b.inks[j].colors == s {
				return j
			}
		}
		j := add(s, 1)
		b.paint = append(b.paint, j)
		return j
	}
	use(white)
	b.outline = use(support + strings.Repeat("K", d))
	for _, suffix := range []string{"MYMKK", "MYMK", "YMW", "MYWWW", "MWYWW", "MCKKK", "MCK", "YCK", "YW", "MWWWW", "MCKK", "MMCK", "YMKKK", "KMYWW", "MYWW", "MYYW", "MKWWW", "YCKKW", "MCWW", "KKKK", "MKKKK"} {
		use(white[:len(white)-len(suffix)] + suffix)
	}
	// 为皮肤、浅色发丝和瞳孔预留相邻的明度阶梯，避免大面积装饰挤走五官的颜色。
	if d == 10 {
		for _, suffix := range []string{"KMMYWW", "MMWYWW", "MWYWWW", "KMYYWWWW", "KMYWWW", "KKMMYWWW", "MMYKWWW", "KKKKKKKK", "MKKKKKK", "MCKKKK", "MWWWWWW", "MMWWYW", "KMYWWWW", "MMYWWWW", "MWWYWW", "MMYWWW", "WKYMYWW"} {
			use(white[:len(white)-len(suffix)] + suffix)
		}
	}
	// 模板内蓝灰发丝与浅色发梢相接，给这组冷暖过渡色单独留出配方。
	if d == 10 && o.Layout == 1 {
		for _, suffix := range []string{"CMCKW", "MWWWK", "MKWWK", "CMWKW", "KMWKW", "MMYKW", "CMKWK", "MCKWK"} {
			use(white[:len(white)-len(suffix)] + suffix)
		}
	}
	targets := samples(src, hints, o.Layout)
	rows, err := o.options(ctx, b, support)
	if err != nil {
		return b, err
	}
	for _, target := range targets {
		if ctx.Err() != nil {
			return b, ctx.Err()
		}
		best, score := 0, math.Inf(1)
		for j, r := range rows {
			dist := printCost(target.lab, r.lab, score-r.cost) + r.cost
			if dist < score {
				score, best = dist, j
			}
		}
		pick := rows[best]
		// 很相似的两种配方容易把光滑的皮肤切成碎环，故在聚类时先合并。
		nearest := math.Inf(1)
		for _, j := range b.paint {
			nearest = min(nearest, printCost(b.inks[j].lab, pick.lab, nearest))
		}
		if nearest > 25 && len(b.paint) < 78 {
			use(pick.seq)
		}
	}
	// 保留三阳开泰自动选出的绿发配方，再补上金发、面颊及绒帽的相邻色阶。
	if d == 10 && o.Layout == 2 {
		for _, suffix := range []string{"MWWYYW", "KWMYWW", "MYMMYKW", "YYYKW", "KWMYWWWWW"} {
			use(white[:len(white)-len(suffix)] + suffix)
		}
	}
	return b, nil
}
