package studio

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"sort"
)

// 每个采样格切成千份来定位轮廓。几何判断用整数，最后写 3MF 才换成毫米。
// col 指向整列配方，0 表示矩形外部。相邻颜色、不同高度共享同一条折线。
const subpixel = 1000

type xy struct{ x, y int }

func (a xy) before(b xy) bool { return a.y < b.y || a.y == b.y && a.x < b.x }
func turn(a, b, c xy) int64   { return int64(b.x-a.x)*int64(c.y-a.y) - int64(b.y-a.y)*int64(c.x-a.x) }

type outline struct {
	a, b xy
	l, r int
}
type drawing struct {
	edges []outline
	raw   int
	cuts  int
}

// 由四邻接边构造平面图。只有交会处和外框角点需要打断路径。
// 四块色区仅在角上接触时，分成两个三叉点，避免出现非流形竖边。
func vectorize(col []int, w, h int, detail []byte, mm float64) drawing {
	var dr drawing
	var lines []stroke
	stride := w + 1
	adj := make([]byte, (w+1)*(h+1))
	get := func(x, y int) int {
		if x < 0 || x >= w || y < 0 || y >= h {
			return 0
		}
		return col[y*w+x]
	}
	for y := 0; y <= h; y++ {
		for x := 0; x <= w; x++ {
			i := y*stride + x
			a := get(x, y)
			if x < w && a != get(x, y-1) {
				adj[i] |= 1
				adj[i+1] |= 4
				dr.raw++
			}
			if y < h && a != get(x-1, y) {
				adj[i] |= 2
				adj[i+stride] |= 8
				dr.raw++
			}
		}
	}
	off := [4]int{1, stride, -1, -stride}
	visit := make([]byte, len(adj))
	pos := func(i, d int) xy {
		v := xy{i % stride * subpixel, i / stride * subpixel}
		if adj[i] == 15 {
			// 选同一条对角线进行短边倒角，两侧材料直接复用端点。
			if d == 0 || d == 1 {
				v.x += 170
				v.y += 170
			} else {
				v.x -= 170
				v.y -= 170
			}
		}
		return v
	}
	junction := func(i int) bool {
		x, y := i%stride, i/stride
		return bits.OnesCount8(adj[i]) != 2 || (x == 0 || x == w) && (y == 0 || y == h)
	}
	var trail []xy
	walk := func(i, d int) {
		x, y := i%stride, i/stride
		var l, r int
		switch d {
		case 0:
			l, r = get(x, y), get(x, y-1)
		case 1:
			l, r = get(x-1, y), get(x, y)
		case 2:
			l, r = get(x-1, y-1), get(x-1, y)
		case 3:
			l, r = get(x, y-1), get(x-1, y-1)
		}
		start := i
		trail = append(trail[:0], pos(i, d))
		for {
			visit[i] |= 1 << d
			i += off[d]
			rev := d ^ 2
			visit[i] |= 1 << rev
			trail = append(trail, pos(i, rev))
			if i == start || junction(i) {
				break
			}
			d = bits.TrailingZeros8(adj[i] &^ (1 << rev))
		}
		// 人物、文字保留更多转折。大块装饰采用更宽的弦差，限制微小锯齿。
		limit := .082
		if detail[l] == 1 || detail[r] == 1 {
			limit = .041
		}
		if detail[l] == 2 || detail[r] == 2 {
			limit = min(limit, .032)
		}
		if detail[l] == 4 || detail[r] == 4 {
			limit = .025
		}
		if l == 0 || r == 0 {
			limit = .001
		}
		lines = append(lines, stroke{raw: slices.Clone(trail), l: l, r: r, tol: min(.96, limit/mm) * subpixel})
	}
	for i, m := range adj {
		if m == 0 || !junction(i) {
			continue
		}
		if m == 15 {
			x, y := i%stride, i/stride
			l, r := get(x-1, y), get(x, y-1)
			if l != r {
				dr.edges = append(dr.edges, outline{pos(i, 2), pos(i, 0), l, r})
			}
			dr.cuts++
		}
		for rest := m &^ visit[i]; rest != 0; rest = m &^ visit[i] {
			walk(i, bits.TrailingZeros8(rest))
		}
	}
	// 完全闭合且不含分支的色岛。
	for i, m := range adj {
		if rest := m &^ visit[i]; rest != 0 {
			walk(i, bits.TrailingZeros8(rest))
		}
	}
	dr.edges = fitDrawing(dr.edges, lines)
	return dr
}

func d2(p, a, b xy) float64 {
	dx, dy := float64(b.x-a.x), float64(b.y-a.y)
	x, y := float64(p.x-a.x), float64(p.y-a.y)
	if v := dx*dx + dy*dy; v != 0 {
		u := max(0., min(1., (x*dx+y*dy)/v))
		x -= u * dx
		y -= u * dy
	}
	return x*x + y*y
}

// 平滑拐点后按弦差递归简化。对原始格线也限制最大偏离，防止穿过相邻的细线。
// 真正的直角和开口端点保持原位。
func fitStroke(raw []xy, tol float64, safe bool) []xy {
	if len(raw) < 3 {
		return raw
	}
	n := len(raw) - 1
	p := slices.Clone(raw)
	for i := 1; i < n; i++ {
		a, b, c := raw[i-1], raw[i], raw[i+1]
		if turn(a, b, c) == 0 {
			continue
		}
		if i >= 2 && i+2 <= n && turn(raw[i-2], a, b) == 0 && turn(b, c, raw[i+2]) == 0 {
			continue
		}
		p[i] = xy{(a.x + 2*b.x + c.x + 2) / 4, (a.y + 2*b.y + c.y + 2) / 4}
	}
	// 先拟合长弧；疑似相交处收紧误差至半格内。
	deviation := 490.
	if !safe && n > 6 {
		deviation = min(1250., 630.+tol*.85)
		q := slices.Clone(p)
		for i := 2; i+2 <= n; i++ {
			if turn(raw[i-2], raw[i-1], raw[i]) == 0 && turn(raw[i], raw[i+1], raw[i+2]) == 0 && turn(raw[i-1], raw[i], raw[i+1]) != 0 {
				continue
			}
			a, b, c := q[i-1], q[i], q[i+1]
			p[i] = xy{(a.x + 2*b.x + c.x + 2) / 4, (a.y + 2*b.y + c.y + 2) / 4}
		}
	}
	res := make([]xy, 1, min(32, len(raw)))
	res[0] = p[0]
	var split func(int, int)
	split = func(lo, hi int) {
		best, idx := 1., -1
		a, b := p[lo], p[hi]
		for i := lo + 1; i < hi; i++ {
			bound := deviation
			if i <= 1 || i >= n-1 {
				bound = 490
			}
			v := max(d2(p[i], a, b)/(tol*tol), d2(raw[i], a, b)/(bound*bound))
			if v > best {
				best = v
				idx = i
			}
		}
		if idx > lo {
			split(lo, idx)
			split(idx, hi)
		} else {
			res = append(res, b)
		}
	}
	split(0, n)
	return res
}

// 在所有顶点上从下向上扫过一张二维材料截面。相同 Y 按 X 排序，等价于无穷小剪切。
// 每个活动区间都保留尚未封口的凹链。只在原有轮廓点间连对角线，不插入 T 形接缝。
// 外轮廓、嵌套孔洞及多岛用同一遍扫描处理。
type edge2 struct{ a, b int }
type frontier struct {
	left, right edge2
	chain       []int
}

func (dr *drawing) solid(ink []byte, id byte) (slab, error) {
	var s slab
	vertices := make(map[xy]int)
	var pts []xy
	var next [][2]int
	var degree []byte
	point := func(v xy) int {
		if i, ok := vertices[v]; ok {
			return i
		}
		i := len(pts)
		vertices[v] = i
		pts = append(pts, v)
		next = append(next, [2]int{-1, -1})
		degree = append(degree, 0)
		s.xy = append(s.xy, corner{v.x, v.y, 0})
		return i
	}
	var expected int64
	for _, e := range dr.edges {
		if (ink[e.l] == id) == (ink[e.r] == id) {
			continue
		}
		a, b := e.a, e.b
		if ink[e.r] == id {
			a, b = b, a
		}
		i, j := point(a), point(b)
		if i == j {
			return s, errors.New("矢量轮廓含零长度边")
		}
		s.wall(i*2, j*2)
		expected += turn(xy{}, a, b)
		degree[i]++
		degree[j]++
		if b.before(a) {
			i, j = j, i
		}
		if next[i][0] < 0 {
			next[i][0] = j
		} else {
			next[i][1] = j
		}
	}
	order := make([]int, len(pts))
	for i := range pts {
		if degree[i] != 2 {
			return s, fmt.Errorf("轮廓交点 %v 的度数为 %d", pts[i], degree[i])
		}
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int {
		if pts[i].y != pts[j].y {
			return pts[i].y - pts[j].y
		}
		return pts[i].x - pts[j].x
	})
	var area int64
	clip := func(i, j, k int) bool {
		a := turn(pts[i], pts[j], pts[k])
		if a <= 0 {
			return false
		}
		s.cap(2*i, 2*j, 2*k)
		area += a
		return true
	}
	extend := func(q []int, v int, left bool) []int {
		if left {
			for len(q) > 1 && clip(q[0], q[1], v) {
				q = q[1:]
			}
			q = append(q, 0)
			copy(q[1:], q[:len(q)-1])
			q[0] = v
		} else {
			for len(q) > 1 && clip(q[len(q)-2], q[len(q)-1], v) {
				q = q[:len(q)-1]
			}
			q = append(q, v)
		}
		return q
	}
	var active []frontier
	for _, i := range order {
		v := pts[i]
		side := func(e edge2) int64 { return turn(pts[e.a], pts[e.b], v) }
		t := sort.Search(len(active), func(j int) bool { return side(active[j].right) >= 0 })
		j, k := next[i][0], next[i][1]
		if k >= 0 {
			if turn(v, pts[j], pts[k]) > 0 {
				j, k = k, j
			}
			l, r := edge2{i, j}, edge2{i, k}
			if t == len(active) || side(active[t].left) > 0 {
				active = slices.Insert(active, t, frontier{l, r, []int{i}})
			} else {
				f := active[t]
				peak := 0
				for n, u := range f.chain {
					if pts[f.chain[peak]].before(pts[u]) {
						peak = n
					}
				}
				tail := slices.Clone(f.chain[peak:])
				a := extend(f.chain[:peak+1], i, false)
				b := extend(tail, i, true)
				active[t] = frontier{f.left, l, a}
				active = slices.Insert(active, t+1, frontier{r, f.right, b})
			}
			continue
		}
		if t == len(active) {
			return s, fmt.Errorf("轮廓缺少上游边 %v", v)
		}
		f := &active[t]
		if j >= 0 {
			switch i {
			case f.left.b:
				f.left = edge2{i, j}
				f.chain = extend(f.chain, i, true)
			case f.right.b:
				f.right = edge2{i, j}
				f.chain = extend(f.chain, i, false)
			default:
				return s, fmt.Errorf("轮廓发生交叉 %v", v)
			}
		} else if f.left.b == i && f.right.b == i {
			for n := 1; n < len(f.chain); n++ {
				if !clip(f.chain[n-1], f.chain[n], i) {
					return s, fmt.Errorf("轮廓封口失败 %v", v)
				}
			}
			active = slices.Delete(active, t, t+1)
		} else {
			if t+1 >= len(active) || f.right.b != i || active[t+1].left.b != i {
				return s, fmt.Errorf("孔洞接缝错位 %v", v)
			}
			g := active[t+1]
			a := extend(f.chain, i, false)
			b := extend(g.chain, i, true)
			f.chain = append(a, b[1:]...)
			f.right = g.right
			active = slices.Delete(active, t+1, t+2)
		}
	}
	if len(active) != 0 || area != expected {
		return s, fmt.Errorf("材料截面积不闭合 %d / %d", area, expected)
	}
	return s, nil
}
