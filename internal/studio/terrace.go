package studio

import (
	"slices"
)

// Tops 表示各像素在公共白底上方的总层数；最后 Layers 层为光学配方。
func (p PrintPlan) relief() bool { return p.art != nil || len(p.Tops) > 0 }
func (p PrintPlan) baseMM() float64 {
	if p.relief() {
		return float64(p.Base) * .2
	}
	return float64(p.Base) * p.Height
}
func (p PrintPlan) count() int {
	if len(p.Steps) > 0 {
		return len(p.Steps)
	}
	if p.relief() {
		return int(slices.Max(p.Tops))
	}
	return p.Layers
}
func (p PrintPlan) recipe(i int) (uint64, bool) {
	n := codeBytes(p.Layers)
	var code uint64
	for _, b := range p.Codes[i*n : (i+1)*n] {
		code = code<<8 | uint64(b)
	}
	return code, code == (uint64(1)<<(8*n))-1
}
func (p PrintPlan) raster(z int) []byte {
	var table schedule
	if len(p.Steps) > 0 {
		table, _ = parseSchedule(p.Steps, p.Tops, p.Layers)
	}
	pixels := make([]byte, p.W*p.H)
	for i := range pixels {
		x, y := i%p.W, p.H-1-i/p.W
		if p.Down {
			x = p.W - 1 - x
		}
		n := y*p.W + x
		layer := z
		depth := p.Layers
		if p.relief() {
			top := int(p.Tops[n])
			if len(p.Steps) > 0 {
				band := table.bands[top]
				top = band.end
				depth = band.end - band.start
			}
			if z >= top {
				pixels[i] = 255
				continue
			}
			layer = z - (top - depth)
			if layer < 0 {
				pixels[i] = 1
				continue
			}
		}
		shift := 4 * (depth - 1 - layer)
		if p.Down {
			shift = 4 * layer
		}
		code, clear := p.recipe(n)
		pixels[i] = byte(code >> shift & 15)
		if clear {
			pixels[i] = 1
		}
	}
	return pixels
}
