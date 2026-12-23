package studio

// 层内沿 X 扫描同色连续区间。相邻行在同一组边界点接缝，
// 只为外轮廓生成侧壁，避免每个像素各生成一个独立方块。
type corner struct{ x, y, sector int }
type face [3]int
type slab struct {
	xy  []corner
	tri []face
}

func (s *slab) cap(a, b, c int) {
	s.tri = append(s.tri, face{a + 1, b + 1, c + 1}, face{a, c, b})
}
func (s *slab) wall(a, b int) {
	s.tri = append(s.tri, face{a, b, b + 1}, face{a, b + 1, a + 1})
}

func slabMesh(p []byte, w, h int, ink byte) slab {
	var mesh slab
	vertices := map[corner]int{}
	has := func(x, y int) bool { return x >= 0 && y >= 0 && x < w && y < h && p[y*w+x] == ink }
	point := func(x, y, row int) int {
		v := corner{x, y, 0}
		// 仅在对角接触的两块材质之间拆分顶点，保持每条边恰好有两个邻面。
		if row == y && has(x-1, y-1) == has(x, y) && has(x, y-1) == has(x-1, y) && has(x, y) != has(x-1, y) {
			v.sector = 1
		}
		if i, ok := vertices[v]; ok {
			return i
		}
		i := len(mesh.xy) * 2
		vertices[v] = i
		mesh.xy = append(mesh.xy, v)
		return i
	}
	var lower, upper []int
	for y := 0; y < h; y++ {
		for x := 0; x < w; {
			if !has(x, y) {
				x++
				continue
			}
			left := x
			for x < w && has(x, y) {
				x++
			}
			lower = lower[:0]
			upper = upper[:0]
			for k := left; k <= x; k++ {
				if k == left || k == x || has(k-1, y-1) != has(k, y-1) {
					v := point(k, y, y)
					if k > left && !has(k-1, y-1) {
						mesh.wall(lower[len(lower)-1], v)
					}
					lower = append(lower, v)
				}
				if k == left || k == x || has(k-1, y+1) != has(k, y+1) {
					v := point(k, y+1, y)
					if k > left && !has(k-1, y+1) {
						mesh.wall(v, upper[len(upper)-1])
					}
					upper = append(upper, v)
				}
			}
			mesh.wall(upper[0], lower[0])
			mesh.wall(lower[len(lower)-1], upper[len(upper)-1])
			i, j := 0, 0
			for i+1 < len(lower) || j+1 < len(upper) {
				if j+1 == len(upper) || (i+1 < len(lower) && mesh.xy[lower[i+1]/2].x <= mesh.xy[upper[j+1]/2].x) {
					mesh.cap(lower[i], lower[i+1], upper[j])
					i++
				} else {
					mesh.cap(lower[i], upper[j+1], upper[j])
					j++
				}
			}
		}
	}
	return mesh
}
