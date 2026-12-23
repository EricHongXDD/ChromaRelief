package studio

import "math"

// 分割边沿会切断原有的大色块，留下比喷嘴小得多的碎片。只处理被本次更新截断的色块。
// 未标注区的小残片可收进紧邻的同一人像区；保护区则向原色块内侧退让，保留原笔画。
func (p *painter) mendPortraitEdges(m *portraitMap, before []byte, src []uint32, o printStyle) {
	w := p.w
	a := p.colors
	seen := make([]byte, len(a))
	moves := [4]int{-1, 1, -w, w}
	valid := func(i, d int) bool {
		return i+d >= 0 && i+d < len(a) && !(d == 1 && i%w == w-1 || d == -1 && i%w == 0)
	}
	limit := max(2, int(math.Round(min(.46, .15*o.Merge)/(p.mm*p.mm))))
	minSize := max(2, int(math.Ceil(.15/(p.mm*p.mm))))
	counts := make([]int, len(p.inks))
	var q, edge []int
	// 只从发生改动的邻边启动，不扫描全图连通块。
	for z, k := range a {
		if k == int(before[z]) || m.labels[z] == 0 {
			continue
		}
		for _, d := range moves {
			s := z + d
			if !valid(z, d) || seen[s] != 0 || before[s] != before[z] || a[s] != int(before[s]) {
				continue
			}
			old := a[s]
			q = append(q[:0], s)
			seen[s] = 1
			edge = edge[:0]
			owner := m.labels[z] >> 3
			role := m.labels[z] & roleBits
			fixed, reject := false, false
			for n := 0; n < len(q) && len(q) <= limit && !reject; n++ {
				i := q[n]
				c := m.labels[i]
				if int(before[i]) != old || c != 0 && c>>3 != owner {
					reject = true
					break
				}
				if c != 0 {
					kind := c & roleBits
					if kind == faceMark {
						reject = true
						break
					}
					if kind == protectedFeature || kind == faceEyes || kind == faceLips {
						fixed = true
					}
					if kind == headHair && !o.CleanHair || kind != headHair && !o.EvenSkin {
						reject = true
						break
					}
				}
				for _, step := range moves {
					if !valid(i, step) {
						continue
					}
					b := i + step
					if a[b] == old {
						if seen[b] == 2 {
							reject = true
							break
						}
						if seen[b] == 0 {
							seen[b] = 1
							q = append(q, b)
						}
					} else if int(before[b]) == old && m.labels[b]>>3 == owner {
						edge = append(edge, b)
					}
				}
			}
			// 标记提前终止的大块，后续从其他边缘碰到它时也跳过。
			for _, i := range q {
				seen[i] = 2
			}
			if reject || len(q) > limit || len(edge) == 0 || o.skipFace(int(owner)-1) {
				continue
			}

			if role == headHair && p.strand(q, w, a, src, func(i int) int { return i }) {
				continue
			}
			if fixed {
				// 涉及眼线、唇边等保护像素时，保持它们的原配方。在同一个被切断的块内回退一小段。
				if len(q) >= minSize || p.inks[old].zone != 1 {
					continue
				}
				start := len(q)
				for n := 0; n < len(q) && len(q) < minSize; n++ {
					i := q[n]
					for _, step := range moves {
						b := i + step
						if !valid(i, step) || a[b] == old || int(before[b]) != old || m.labels[b]>>3 != owner || m.labels[b]&roleBits == faceMark {
							continue
						}
						if (m.labels[b]&roleBits == faceLips || m.labels[b]&roleBits == faceEyes) && len(q) > 1 {
							continue
						}
						a[b] = old
						seen[b] = 2
						q = append(q, b)
						if len(q) >= minSize {
							break
						}
					}
				}
				p.stats.Recolored += len(q) - start
				continue
			}
			best, score := old, 0.
			var label byte
			for _, i := range edge {
				id := a[i]
				if p.inks[id].zone != 1 {
					continue
				}
				counts[id]++
				value := float64(counts[id]) / (9 + math.Sqrt(de00sq(p.inks[id].lab, p.inks[old].lab)))
				if value > score {
					best, score, label = id, value, m.labels[i]
				}
			}
			for _, i := range edge {
				counts[a[i]] = 0
			}
			if best == old {
				continue
			}
			if len(q) >= minSize && (len(edge) < 3 || de00sq(p.inks[best].lab, p.inks[old].lab) > 24*24) {
				continue
			}
			for _, i := range q {
				a[i] = best
				if m.labels[i] == 0 {
					m.labels[i] = label
				}
			}
			p.stats.Removed++
			p.stats.Recolored += len(q)
		}
	}
}
