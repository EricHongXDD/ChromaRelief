package studio

import (
	"math"
	"slices"
)

const goldID = 9

func material(id int) Filament {
	if id == goldID {
		return officialSet[5]
	}
	return stock[id]
}

func codeBytes(depth int) int {
	if depth > 6 {
		return 5
	}
	return 3
}

// 深层配方逐层压缩。用近似感知均匀的平方根空间聚类，每格保留最靠近中心的真实配方。
// 中间状态始终用全精度颜色传播，最后一层再按实际输出的八位颜色去重。
func deepPalette(ids []int, c [9]Coat, depth int) []Point {
	type state struct {
		v    Vec
		code uint64
		err  float64
	}
	pool := []state{{Vec{1, 1, 1}, 0, 0}}
	const n = 36
	lookup := make([]int, n*n*n)
	for l := 1; l < depth; l++ {
		clear(lookup)
		next := make([]state, 0, min(len(pool)*len(ids), n*n*n))
		for _, prev := range pool {
			for _, id := range ids {
				v := c[id].layer(prev.v)
				key := 0
				err := 0.
				for _, a := range v {
					r := math.Sqrt(min(1, max(0, a))) * (n - 1)
					idx := int(r + .5)
					key = key*n + idx
					err += (r - float64(idx)) * (r - float64(idx))
				}
				pos := lookup[key]
				if pos > 0 && next[pos-1].err <= err {
					continue
				}
				s := state{v, prev.code<<4 | uint64(id), err}
				if pos > 0 {
					next[pos-1] = s
				} else {
					next = append(next, s)
					lookup[key] = len(next)
				}
			}
		}
		pool = next
	}
	// 保留每种耗材的纯色端点。
	for _, id := range ids {
		s := state{v: Vec{1, 1, 1}}
		for range depth - 1 {
			s.v = c[id].layer(s.v)
			s.code = s.code<<4 | uint64(id)
		}
		pool = append(pool, s)
	}
	seen := make(map[uint32]bool, len(pool)*2)
	out := make([]Point, 0, len(pool)*2)
	for _, s := range pool {
		for _, id := range ids {
			rgb := srgb(c[id].layer(s.v))
			if !seen[rgb] {
				seen[rgb] = true
				out = append(out, Point{Lab: lab(rgb), RGB: rgb, Code: s.code<<4 | uint64(id)})
			}
		}
	}
	return out
}

// 装饰占用第七个喷头，混色用六色且必须有白色承托。
func groups(accent *int) [][]int {
	if accent == nil {
		return combinations()
	}
	var all [][]int
	var visit func([]int, int)
	visit = func(ids []int, start int) {
		if len(ids) == 6 {
			if slices.Contains(ids, 1) {
				all = append(all, append(slices.Clone(ids), *accent))
			}
			return
		}
		for i := start; i < 9; i++ {
			if i != *accent {
				visit(append(ids, i), i+1)
			}
		}
	}
	visit(nil, 0)
	return all
}

// 同一原色可以出现在固定装饰和混色区域中，分开统计色差。
func (f *Frame) lock(mask []byte, id, depth int, c [9]Coat) {
	v := Vec{1, 1, 1}
	for range depth {
		f.Fixed.Code = f.Fixed.Code<<4 | uint64(id)
		if id != goldID {
			v = c[id].layer(v)
		}
	}
	f.Fixed.RGB = srgb(v)
	if id == goldID {
		f.Fixed.RGB = silkRGB
	}
	f.Fixed.Lab = lab(f.Fixed.RGB)
	f.Split = len(f.Tones)
	index := make(map[int]int)
	for i, m := range mask {
		n := f.Pixels[i]
		if m == 0 || n < 0 {
			continue
		}
		k, ok := index[n]
		if !ok {
			k = len(f.Tones)
			index[n] = k
			f.Tones = append(f.Tones, Tone{Lab: f.Tones[n].Lab})
		}
		f.Tones[n].Count--
		f.Tones[k].Count++
		f.Pixels[i] = k
	}
}
