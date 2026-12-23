package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

// 所有色差均以 D65 白点、标准 sRGB 和 CIE 1976 欧氏距离计算。
type Filament struct {
	Name, ID string
	Hex      string
	TD       float64
}

var stock [9]Filament

func init() {
	b, err := assets.ReadFile("recipes/stock.json")
	if err != nil {
		panic(err)
	}
	if err = json.Unmarshal(b, &stock); err != nil {
		panic(err)
	}
}
func linear(n uint32) float64 {
	s := float64(n&255) / 255
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}
func rgbLinear(rgb uint32) Vec { return Vec{linear(rgb >> 16), linear(rgb >> 8), linear(rgb)} }
func byteSRGB(t float64) uint32 {
	if t <= 0.0031308 {
		t *= 12.92
	} else {
		t = 1.055*math.Pow(t, 1/2.4) - 0.055
	}
	return uint32(math.RoundToEven(min(1, max(0, t)) * 255))
}
func srgb(v Vec) uint32 { return byteSRGB(v[0])<<16 | byteSRGB(v[1])<<8 | byteSRGB(v[2]) }
func curve(t float64) float64 {
	if t > 216.0/24389 {
		return math.Cbrt(t)
	}
	return (24389.0/27*t + 16) / 116
}
func lab(rgb uint32) Vec {
	v := rgbLinear(rgb)
	r, g, b := v[0], v[1], v[2]
	x := curve((0.4124564*r + 0.3575761*g + 0.1804375*b) / 0.95047)
	y := curve(0.2126729*r + 0.7151522*g + 0.072175*b)
	z := curve((0.0193339*r + 0.119192*g + 0.9503041*b) / 1.08883)
	return Vec{116*y - 16, 500 * (x - y), 200 * (y - z)}
}
func sqDist(a, b Vec) float64 { x, y, z := a[0]-b[0], a[1]-b[1], a[2]-b[2]; return x*x + y*y + z*z }

type Options struct {
	Layers      int
	Height      float64
	Profiles    [9]*Profile
	Accent      *int
	Mask        []byte
	Tops, Zones []byte
	width       int
}
type Coat struct{ E, A Vec }

func coats(o Options) (c [9]Coat) {
	for i, f := range stock {
		p := o.Profiles[i]
		if p == nil {
			var rgb uint32
			fmt.Sscanf(f.Hex, "#%x", &rgb)
			// 缺少实测值时把 TD 处剩余透射近似为 2%，仅供试配。
			k := -math.Log(.02) / f.TD
			p = &Profile{E: rgbLinear(rgb), K: Vec{k, k, k}}
		}
		c[i].E = p.E
		for j, k := range p.K {
			c[i].A[j] = math.Exp(-k * o.Height)
		}
	}
	return
}
func (c Coat) layer(prev Vec) (v Vec) {
	for i, e := range c.E {
		v[i] = e + (prev[i]-e)*c.A[i]
	}
	return
}

type Point struct {
	Lab    Vec
	RGB    uint32
	Code   uint64
	Axis   int
	Lo, Hi Vec
}

// 配方每层占四位，按从底到面的顺序编码，编号与库存顺序一致。
func palette(ids []int, coats [9]Coat, depth int) []Point {
	if depth > 6 {
		return deepPalette(ids, coats, depth)
	}
	seen := make(map[uint32]struct{}, 4096)
	pts := make([]Point, 0, 4096)
	var visit func(Vec, uint64, int)
	visit = func(prev Vec, code uint64, left int) {
		if left == 0 {
			rgb := srgb(prev)
			if _, ok := seen[rgb]; !ok {
				seen[rgb] = struct{}{}
				pts = append(pts, Point{RGB: rgb, Code: code, Lab: lab(rgb)})
			}
			return
		}
		for _, id := range ids {
			visit(coats[id].layer(prev), code<<4|uint64(id), left-1)
		}
	}
	visit(Vec{1, 1, 1}, 0, depth)
	return pts
}

// 在 Lab 空间建立带包围盒的平衡树，不用抽样配方或近似最近邻。
func tree(a []Point) {
	if len(a) == 0 {
		return
	}
	lo, hi := a[0].Lab, a[0].Lab
	for i := range a {
		for k, v := range a[i].Lab {
			lo[k] = min(lo[k], v)
			hi[k] = max(hi[k], v)
		}
	}
	d := 0
	for k := 1; k < 3; k++ {
		if hi[k]-lo[k] > hi[d]-lo[d] {
			d = k
		}
	}
	mid := len(a) / 2
	l, r := 0, len(a)-1
	for l < r {
		x := a[(l+r)/2].Lab[d]
		i, j := l, r
		for i <= j {
			for a[i].Lab[d] < x {
				i++
			}
			for a[j].Lab[d] > x {
				j--
			}
			if i <= j {
				a[i], a[j] = a[j], a[i]
				i++
				j--
			}
		}
		if mid <= j {
			r = j
		} else if mid >= i {
			l = i
		} else {
			break
		}
	}
	a[mid].Axis = d
	a[mid].Lo = lo
	a[mid].Hi = hi
	tree(a[:mid])
	tree(a[mid+1:])
}
func nearest(a []Point, q Vec, best *Point, dist float64) (*Point, float64) {
	if len(a) == 0 {
		return best, dist
	}
	mid := len(a) / 2
	p := &a[mid]
	bound := 0.
	for i, v := range q {
		w := max(p.Lo[i]-v, v-p.Hi[i], 0)
		bound += w * w
	}
	if bound > dist {
		return best, dist
	}
	if d := sqDist(p.Lab, q); d < dist || (d == dist && (best == nil || p.Code < best.Code)) {
		best = p
		dist = d
	}
	if len(a) > 1 {
		first, second := a[:mid], a[mid+1:]
		if q[p.Axis] > p.Lab[p.Axis] {
			first, second = second, first
		}
		best, dist = nearest(first, q, best, dist)
		return nearest(second, q, best, dist)
	}
	return best, dist
}

type Tone struct {
	Lab   Vec
	Count int
}
type Frame struct {
	// 原图色保留在 Tones，只有实际调整的分区追加独立的匹配目标。
	start    int
	adjusted []Vec
	Fixed    Point
	Split    int
	Tones    []Tone
	Pixels   []int
	Count    int
}
type Rank struct {
	IDs               []int
	Mean, Max, Within float64
	Colors            int
}
type Result struct {
	Portrait *portraitPreview `json:",omitempty"`
	Steps    []int
	Ranks    []Rank
	Pixels   []byte
}

func combinations() (out [][]int) {
	for a := 0; a < 9; a++ {
		for b := a + 1; b < 9; b++ {
			ids := make([]int, 0, 7)
			for j := 0; j < 9; j++ {
				if j != a && j != b {
					ids = append(ids, j)
				}
			}
			out = append(out, ids)
		}
	}
	return
}

type Hit struct {
	RGB   uint32
	Code  uint64
	Delta float64
}

func evaluate(ctx context.Context, f Frame, ids []int, c [9]Coat, depth int, render bool) (Rank, []byte) {
	mix := ids
	if f.Split > 0 {
		mix = ids[:6]
	}
	pts := palette(mix, c, depth)
	tree(pts)
	r := Rank{IDs: ids, Colors: len(pts)}
	var hits []Hit
	if render {
		hits = make([]Hit, len(f.Tones))
	}
	for i, t := range f.Tones {
		if i%512 == 0 && ctx.Err() != nil {
			return r, nil
		}
		if t.Count == 0 {
			continue
		}
		var best *Point
		var d float64
		if f.Split > 0 && i >= f.Split {
			best = &f.Fixed
			d = sqDist(t.Lab, best.Lab)
		} else {
			target := f.targetLab(i)
			best, d = nearest(pts, target, nil, math.Inf(1))
			if target != t.Lab {
				d = sqDist(t.Lab, best.Lab)
			}
		}
		de := math.Sqrt(d)
		if render {
			hits[i] = Hit{best.RGB, best.Code, de}
		}
		r.Mean += de * float64(t.Count)
		r.Max = max(de, r.Max)
		if de <= 5 {
			r.Within += float64(t.Count)
		}
	}
	r.Mean /= float64(f.Count)
	r.Within *= 100 / float64(f.Count)
	if !render {
		return r, nil
	}
	// 每像素依次为 RGB、三或五字节层序和两字节色差。
	stride := 5 + codeBytes(depth)
	buf := make([]byte, len(f.Pixels)*stride)
	for i, n := range f.Pixels {
		if n < 0 {
			continue
		}
		putHit(buf[i*stride:(i+1)*stride], hits[n])
	}
	return r, buf
}
func solve(ctx context.Context, f Frame, o Options, selected []int) Result {
	c := coats(o)
	var adaptive *adaptiveFrame
	if len(o.Tops) > 0 {
		adaptive = prepareAdaptive(o, f)
	} else if o.Accent != nil {
		f.lock(o.Mask, *o.Accent, o.Layers, c)
	}
	var result Result
	if adaptive != nil {
		result.Steps = adaptive.plan.steps
	}
	score := func(ids []int, render bool) (Rank, []byte) {
		if adaptive != nil {
			return adaptive.evaluate(ctx, ids, c, o.Accent, render)
		}
		return evaluate(ctx, f, ids, c, o.Layers, render)
	}
	if len(selected) == 0 {
		combos := groups(o.Accent)
		if adaptive != nil {
			combos = slices.DeleteFunc(combos, func(ids []int) bool { return !slices.Contains(ids, 1) })
		}
		result.Ranks = make([]Rank, len(combos))
		var next atomic.Int32
		var wg sync.WaitGroup
		for range min(6, runtime.GOMAXPROCS(0)) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for ctx.Err() == nil {
					j := int(next.Add(1)) - 1
					if j >= len(combos) {
						return
					}
					result.Ranks[j], _ = score(combos[j], false)
				}
			}()
		}
		wg.Wait()
		if ctx.Err() != nil {
			return Result{}
		}
		slices.SortStableFunc(result.Ranks, func(a, b Rank) int {
			if a.Mean != b.Mean {
				if a.Mean < b.Mean {
					return -1
				}
				return 1
			}
			// 色差相同时，优先使用白料背板且可达颜色更多的组合。
			if slices.Contains(a.IDs, 1) != slices.Contains(b.IDs, 1) {
				if slices.Contains(a.IDs, 1) {
					return -1
				}
				return 1
			}
			return b.Colors - a.Colors
		})
		selected = result.Ranks[0].IDs
	}
	_, result.Pixels = score(selected, true)
	if adaptive != nil {
		adaptive.collapse(&result)
	}
	return result
}
