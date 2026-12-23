package studio

// 在空间哈希中逐条复核简化后的折线，不允许跨越孔洞、穿过共享边、折返重叠。
// 高曲率区域出现冲突时，仅局部收紧误差，其他轮廓仍可长距离合并。
type stroke struct {
	raw, fitted []xy
	l, r        int
	tol         float64
	safe        bool
}

func crossed(e, f outline) bool {
	a, b, c, d := e.a, e.b, f.a, f.b
	if max(a.x, b.x) < min(c.x, d.x) || min(a.x, b.x) > max(c.x, d.x) || max(a.y, b.y) < min(c.y, d.y) || min(a.y, b.y) > max(c.y, d.y) {
		return false
	}
	if a == d || b == c || b == d || a == c {
		if b == c || b == d {
			a, b = b, a
		}
		if a == d {
			c, d = d, c
		}
		return turn(a, b, d) == 0 && (b.x-a.x)*(d.x-a.x)+(b.y-a.y)*(d.y-a.y) > 0
	}
	s, t := turn(a, b, c), turn(a, b, d)
	if s < 0 && t < 0 || s > 0 && t > 0 {
		return false
	}
	s, t = turn(c, d, a), turn(c, d, b)
	return !(s < 0 && t < 0 || s > 0 && t > 0)
}
func fitDrawing(seed []outline, lines []stroke) []outline {
	var es []outline
	var ids []int
	for round := 0; round < 5; round++ {
		es = append(es[:0], seed...)
		ids = ids[:0]
		for range seed {
			ids = append(ids, -1)
		}
		for i := range lines {
			line := &lines[i]
			if line.fitted == nil || round == 4 {
				line.safe = line.safe || round == 4
				line.fitted = fitStroke(line.raw, line.tol, line.safe)
			}
			for j := 1; j < len(line.fitted); j++ {
				es = append(es, outline{line.fitted[j-1], line.fitted[j], line.l, line.r})
				ids = append(ids, i)
			}
		}
		if round == 4 {
			break
		}
		retry := false
		protect := func(i int) {
			if i >= 0 && !lines[i].safe {
				lines[i].fitted = nil
				lines[i].safe = true
				retry = true
			}
		}
		tiles := make(map[int][]int, len(es)/5)
		for i, e := range es {
			const stride = 8 * subpixel
			for y := min(e.a.y, e.b.y) / stride; y <= max(e.a.y, e.b.y)/stride; y++ {
				for x := min(e.a.x, e.b.x) / stride; x <= max(e.a.x, e.b.x)/stride; x++ {
					key := y*4096 + x
					for _, k := range tiles[key] {
						if crossed(e, es[k]) {
							protect(ids[i])
							protect(ids[k])
						}
					}
					tiles[key] = append(tiles[key], i)
				}
			}
		}
		if !retry {
			break
		}
	}
	return es
}
