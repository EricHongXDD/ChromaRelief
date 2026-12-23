package studio

import (
	"math"
	"slices"
)

// 窗格与福字可能仅有一处细笔相接。对金色区域取内部骨干，在每条连通骨干中
// 表决台阶高度，再沿原金色轮廓向外传播。不会裁去笔锋或在圆弧中间直接跳高。
func (p *painter) levelDecorations(b swatchBook, hints []hint) {
	a, w, h := p.colors, p.w, p.h
	core := make([]byte, len(a))
	isgold := func(i int) bool { return a[i] == b.letter || a[i] == b.gold }
	radius := max(1, int(math.Round(float64(w)*.00265)))
	for i := range a {
		if !isgold(i) || hints[i]&coin == 0 {
			continue
		}
		x, y := i%w, i/w
		ok := x >= radius && x+radius < w && y >= radius && y+radius < h
		for u := -radius; ok && u <= radius; u++ {
			for v := -radius; v <= radius; v++ {
				if u*u+v*v <= radius*radius && !isgold(i+v*w+u) {
					ok = false
					break
				}
			}
		}
		if ok {
			core[i] = 1
		}
	}
	var q, spread []int
	around := func(i int, f func(int)) {
		if i%w > 0 {
			f(i - 1)
		}
		if i%w+1 < w {
			f(i + 1)
		}
		if i >= w {
			f(i - w)
		}
		if i+w < len(a) {
			f(i + w)
		}
	}
	for i, code := range core {
		if code != 1 {
			continue
		}
		q = append(q[:0], i)
		core[i] = 2
		lower := 0
		for k := 0; k < len(q); k++ {
			j := q[k]
			if a[j] == b.gold {
				lower++
			}
			around(j, func(n int) {
				if core[n] == 1 {
					core[n] = 2
					q = append(q, n)
				}
			})
		}
		c := b.letter
		if 2*lower > len(q) {
			c = b.gold
		}
		for _, j := range q {
			a[j] = c
		}
		spread = append(spread, q...)
	}
	for k := 0; k < len(spread); k++ {
		i := spread[k]
		around(i, func(j int) {
			if core[j] == 0 && isgold(j) {
				core[j] = 2
				a[j] = a[i]
				spread = append(spread, j)
			}
		})
	}
	// 题字多处撇捺与底部波纹接近。只把完整落入题字框的轮廓升到最高层，
	// 不以滤波前的个别金色像素裁切同一笔画。
	for i := range a {
		if !isgold(i) || core[i] != 0 {
			continue
		}
		core[i] = 3
		q = append(q[:0], i)
		title := true
		for k := 0; k < len(q); k++ {
			u := q[k]
			x, y := u%w, u/w
			if 100*x < 31*w || 100*x > 69*w || 1000*y < 916*h || 1000*y > 980*h {
				title = false
			}
			around(u, func(v int) {
				if core[v] == 0 && isgold(v) {
					core[v] = 3
					q = append(q, v)
				}
			})
		}
		ink := b.gold
		if title {
			ink = b.letter
		}
		for _, j := range q {
			a[j] = ink
		}
	}
	// 书法横画与窗格发生大面积粘连时，用设计稿选区消歧，只移动原有的金色面。
	for i, hint := range hints {
		if hint&raisedStroke != 0 && a[i] == b.gold {
			a[i] = b.letter
		}
	}
	// 对四条外框分别测量第一条连续红线的位置，消除渲染高光留下的孤线。
	p.squareRim(b)

}

// 仅年画版式存在闭合的外边框。取中位数避免四角纹、落款和渲染阴影干扰。
// 只在红色和底色之间调整，其他图案和题字不被覆盖。
func (p *painter) squareRim(b swatchBook) {
	a, w, h := p.colors, p.w, p.h
	trim := func(offset, n, along, inward int) int {
		sample := make([]int, 0, n)
		probe := max(3, int(math.Round(.57/p.mm)))
		for k := n / 8; k < 7*n/8; k++ {
			run := 0
			for j := 0; j < min(h, w, max(4, w/55)); j++ {
				if a[offset+k*along+j*inward] == b.red {
					run++
				} else {
					run = 0
				}
				if run >= probe {
					sample = append(sample, j+1-probe)
					break
				}
			}
		}
		if len(sample) == 0 {
			return -1
		}
		slices.Sort(sample)
		return sample[len(sample)/2]
	}
	left := trim(0, h, w, 1)
	right := trim(w-1, h, w, -1)
	top := trim(0, w, 1, w)
	bottom := trim(len(a)-w, w, 1, -w)
	if min(left, right, top, bottom) < 0 {
		return
	}
	thick := max(2, int(math.Round(.92/p.mm)))
	for i, c := range a {
		if c != b.red && c != b.bg {
			continue
		}
		x, y := i%w, i/w
		edge := min(x-left, w-1-x-right, y-top, h-1-y-bottom)
		if edge < 0 {
			a[i] = b.bg
		} else if edge < thick {
			a[i] = b.red
		}
	}
}
