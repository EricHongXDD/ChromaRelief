package studio

import (
	"math/rand"
	"testing"
)

func closedSection(t *testing.T, m slab) int64 {
	t.Helper()
	edges := map[[2]int]int{}
	var total int64
	for _, f := range m.tri {
		for j, a := range f {
			edges[[2]int{a, f[(j+1)%3]}]++
		}
		if f[0]&f[1]&f[2]&1 != 0 {
			point := func(k int) xy { v := m.xy[f[k]/2]; return xy{v.x, v.y} }
			area := turn(point(0), point(1), point(2))
			if area <= 0 {
				t.Fatal("退化或反向的顶面", f)
			}
			total += area
		}
	}
	for edge, k := range edges {
		if k != 1 || edges[[2]int{edge[1], edge[0]}] != 1 {
			t.Fatal("边没有配对", edge, k)
		}
	}
	return total
}
func TestVectorSections(t *testing.T) {
	r := rand.New(rand.NewSource(17))
	for it := 0; it < 720; it++ {
		w, h := 3, 3
		if it >= 512 {
			w, h = 5+r.Intn(29), 4+r.Intn(24)
		}
		p := make([]int, w*h)
		for i := range p {
			if it < 512 {
				p[i] = 1 + (it>>i)&1
			} else {
				p[i] = 1 + r.Intn(4)
				switch r.Intn(4) {
				case 0:
					if i >= w {
						p[i] = p[i-w]
					}
				case 1:
					if i%w > 0 {
						p[i] = p[i-1]
					}
				}
			}
		}
		d := vectorize(p, w, h, []byte{0, 1, 2, 3, 4}, .1)
		var total int64
		for id := byte(0); id < 3; id++ {
			m, e := d.solid([]byte{255, 0, 1, 2, 0}, id)
			if e != nil {
				t.Fatal(it, w, h, id, e, p)
			}
			total += closedSection(t, m)
		}
		if total != int64(2*w*h*subpixel*subpixel) {
			t.Fatal("相邻色区未完整覆盖", total, it)
		}
	}
}
func TestVectorSimplification(t *testing.T) {
	p := make([]int, 100*100)
	for i := range p {
		p[i] = 1
		if i%100 > i/100 {
			p[i] = 2
		}
	}
	d := vectorize(p, 100, 100, []byte{0, 3, 3}, .11)
	if len(d.edges) > 16 {
		t.Fatalf("对角线简化不足，原始 %d 边，简化至 %d 边", d.raw, len(d.edges))
	}
}
