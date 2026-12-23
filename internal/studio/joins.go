package studio

func (p *painter) pressMarks(marks []pressJoin) {
	recipe := func(x, y float64) string {
		if !(x >= 0 && x < 590 && y >= 0 && y < 850) {
			return ""
		}
		i := int(y*float64(p.h)/850)*p.w + int(x*float64(p.w)/590)
		return p.inks[p.colors[i]].colors
	}
	for _, m := range marks {
		v := m.XY
		if recipe(v[0], v[1]) == m.From && recipe(v[2], v[3]) == m.To && v[4] <= 3 {
			p.joinMarks([][5]float64{v})
		}
	}
}

// 切片复核中发现的小色岛，按原图中的取样点并入指定邻色。
// 每条记录给出两个点的画稿坐标和物理面积上限。换尺寸或重新配色时，
// 只有色岛仍足够小且两种颜色共边才执行，避免误伤相邻笔画。
func (p *painter) joinMarks(marks [][5]float64) {
	if len(marks) == 0 {
		return
	}
	pixel := func(x, y float64) int {
		if x < 0 || y < 0 || x >= 590 || y >= 850 {
			return -1
		}
		return int(y*float64(p.h)/850)*p.w + int(x*float64(p.w)/590)
	}
	for _, m := range marks {
		seed, target := pixel(m[0], m[1]), pixel(m[2], m[3])
		if seed < 0 || target < 0 || p.colors[seed] == p.colors[target] {
			continue
		}
		from, to := p.colors[seed], p.colors[target]
		limit := int(m[4] / (p.mm * p.mm))
		if limit <= 0 {
			continue
		}
		adjacent := false
		q := []int{seed}
		seen := map[int]bool{seed: true}
		for j := 0; j < len(q) && len(q) <= limit; j++ {
			i := q[j]
			for _, k := range [4]int{i - 1, i + 1, i - p.w, i + p.w} {
				if k < 0 || k >= len(p.colors) || (i%p.w == 0 && k == i-1) || (i%p.w == p.w-1 && k == i+1) {
					continue
				}
				if p.colors[k] == to {
					adjacent = true
				}
				if p.colors[k] == from && !seen[k] {
					seen[k] = true
					q = append(q, k)
				}
			}
		}
		if !adjacent || len(q) > limit {
			continue
		}
		for _, i := range q {
			p.colors[i] = to
		}
		p.stats.Removed++
		p.stats.Recolored += len(q)
	}
}
