package studio

import "testing"

type contactGap struct {
	seed, area int
	ink        byte
}

// 同层的相邻材料无法保证先后顺序。每种材料的每块独立走线都与前一层的覆盖图比较，
// 仅当整个色块均未接触下层时标为离岛。窄接触单独统计，避免把单个采样缺口当成悬空。
func contactReport(w int, prev, current []byte, reports ...func([]int32, int, byte)) (groups int, gaps []contactGap, thin int) {
	seen := make([]bool, len(current))
	var q []int32
	for i, k := range current {
		if k == 0 || seen[i] {
			continue
		}
		seen[i] = true
		groups++
		q = append(q[:0], int32(i))
		contact := 0
		for j := 0; j < len(q); j++ {
			idx := int(q[j])
			if prev[idx] != 0 {
				contact++
			}
			x := idx % w
			for v := idx - w; v <= idx+w; v += w {
				if v < 0 || v >= len(current) {
					continue
				}
				for n := v - min(1, x); n <= v+min(1, w-1-x); n++ {
					if current[n] == k && !seen[n] {
						seen[n] = true
						q = append(q, int32(n))
					}
				}
			}
		}
		if contact*10 < len(q)*3 {
			for _, report := range reports {
				report(q, contact, k)
			}
		}
		if contact == 0 {
			gaps = append(gaps, contactGap{i, len(q), k})
		} else if contact*10 < len(q)*3 {
			thin++
		}
	}
	return
}
func TestLayerContact(t *testing.T) {
	prev := []byte{5, 0, 0, 0, 0, 0, 0, 0, 5, 0, 0, 0}
	current := []byte{5, 5, 6, 6, 0, 0, 0, 0, 2, 2, 2, 2}
	groups, gaps, thin := contactReport(4, prev, current)
	if groups != 3 || len(gaps) != 1 || gaps[0] != (contactGap{2, 2, 6}) || thin != 1 {
		t.Fatal(groups, gaps, thin)
	}
}
func TestJoinMarks(t *testing.T) {
	p := painter{w: 59, h: 85, mm: .1, colors: make([]int, 59*85)}
	for i := range p.colors {
		p.colors[i] = 3
	}
	i := 13*59 + 11
	p.colors[i] = 2
	p.colors[i+9] = 1
	p.joinMarks([][5]float64{{111, 131, 201, 131, .3}, {1, 1, 111, 131, .3}})
	if p.colors[i] != 2 || p.stats.Removed != 0 {
		t.Fatal("跨越间隙或吞并了大块区域")
	}
	p.joinMarks([][5]float64{{111, 131, 121, 131, .3}})
	if p.colors[i] != 3 || p.stats.Removed != 1 || p.stats.Recolored != 1 {
		t.Fatal("指定的邻域合并失败")
	}
}
