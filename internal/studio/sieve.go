package studio

// 在半个喷嘴宽度内抑制过渡色细环。轮廓墨线、脸部和小字减小邻域。
func (p *painter) modeFilter(rounds int) {
	a, w, h := p.colors, p.w, p.h
	tmp := make([]int, len(a))
	hits := make([]int, len(p.inks))
	var slots [64]int
	for range rounds {
		copy(tmp, a)
		for y := 2; y < h-2; y++ {
			for x := 2; x < w-2; x++ {
				i := y*w + x
				c := a[i]
				if a[i-1] == c && a[i+1] == c && a[i-w] == c && a[i+w] == c {
					continue
				}
				r := 2
				if p.special[i] != 0 || p.mm > .125 || p.inks[c].zone == 2 {
					r = 1
				}
				j, top := 0, c
				for yy := y - r; yy <= y+r; yy++ {
					for xx := x - r; xx <= x+r; xx++ {
						if r == 2 && (xx-x)*(xx-x)+(yy-y)*(yy-y) > 5 {
							continue
						}
						k := a[yy*w+xx]
						slots[j] = k
						j++
						hits[k]++
						if hits[k] > hits[top] {
							top = k
						}
					}
				}
				extra := 1
				if p.inks[c].lab[0]+27 < p.inks[top].lab[0] || p.inks[c].zone == 2 {
					extra += 2
				}
				if hits[top] > hits[c]+extra {
					tmp[i] = top
				}
				for t := 0; t < j; t++ {
					hits[slots[t]] = 0
				}
			}
		}
		copy(a, tmp)
	}
}
