package studio

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
)

// 按观察方向自底向上。相同的整列配方只保存一次，空白区编号保留为零。
type finish struct {
	colors string
	rgb    uint32
	lab    Vec
	zone   byte
}
type engraving struct {
	title, order string
	evenSkin     bool
	fineFaceFill bool
	hairLayout   int
	portrait     *portraitMap
	materials    []Filament
	col          []int
	inks         []finish
	paths        drawing
	lit          *image.NRGBA
	stats        EngraveStats
}
type EngraveStats struct {
	Pixels, Islands, Removed, Recolored, Raw, Segments, Facets, Pieces, Count int
	Area, Long, Short                                                         float64
}

func (p PrintPlan) short() float64 { return p.Long * float64(min(p.W, p.H)) / float64(max(p.W, p.H)) }
func (a *engraving) validate(p PrintPlan) error {
	if len(a.inks) > 256 || p.W <= 0 || p.H <= 0 || max(p.W, p.H) > 2600 || p.W*p.H > 4700000 || len(a.col) != p.W*p.H || len(p.Preview) != len(a.col)*3 || len(a.paths.edges) == 0 {
		return errors.New("矢量数据不完整")
	}
	if p.Long < 40 || p.Long > 244 || p.short() > 168 || p.short() < 10 || math.IsNaN(p.Long) {
		return errors.New("超出浮雕与料塔的排布范围")
	}
	if p.Down || p.Height != .08 || p.Base != 2 || len(p.Steps) > 36 || len(a.order) != len(a.materials) || len(a.order) < 1 || len(a.order) > 7 {
		return errors.New("矢量分层或料盘不匹配")
	}
	for _, h := range p.Steps {
		if h != 8 && h != 20 {
			return errors.New("分段层厚不匹配")
		}
	}
	maxLayer := 0
	for _, u := range a.col {
		if u <= 0 || u >= len(a.inks) {
			return errors.New("无效的色区编号")
		}
		maxLayer = max(maxLayer, len(a.inks[u].colors))
	}
	if maxLayer != len(p.Steps)+2 {
		return errors.New("台阶高度和层数不符")
	}
	for _, s := range a.inks[1:] {
		if len(s.colors) == 0 || strings.Trim(s.colors, a.order) != "" {
			return errors.New("存在未绑定的材料")
		}
	}
	return nil
}
func (a *engraving) trace(p *PrintPlan) error {
	// 图像顶部对应打印坐标的正 Y 方向，摆盘仅旋转，不做镜像。
	detail := make([]byte, len(a.inks))
	for i, ink := range a.inks {
		detail[i] = ink.zone
	}
	rev := make([]int, len(a.col))
	n := 0
	for y := 0; y < p.H; y++ {
		for x := 0; x < p.W; x++ {
			i := y*p.W + x
			if x > 0 && a.col[i-1] != a.col[i] {
				n++
			}
			if y > 0 && a.col[i-p.W] != a.col[i] {
				n++
			}
			rev[(p.H-y-1)*p.W+x] = a.col[i]
		}
	}
	if n > 1000000 {
		return errors.New("画面纹理过密，请提高色块合并强度或缩小成品")
	}
	a.paths = vectorize(rev, p.W, p.H, detail, p.Long/float64(max(p.W, p.H)))
	a.stats.Raw = a.paths.raw
	a.stats.Segments = len(a.paths.edges)
	return nil
}

// 只要同一材料的占地不变，就沿 Z 合为一个实体。分段表仍保留每一层的真实厚度。
func (a *engraving) extrude(ctx context.Context, p PrintPlan, write func(slab, int, string, float64, float64, bool) error) error {
	levels := append([]int{20, 20}, p.Steps...)
	z := make([]int, len(levels)+1)
	masks := make([][]byte, len(levels))
	used := make([]bool, len(a.inks))
	for _, j := range a.col {
		used[j] = true
	}
	for i, h := range levels {
		z[i+1] = z[i] + h
		m := make([]byte, len(a.inks))
		for j, f := range a.inks {
			if used[j] && len(f.colors) > i {
				m[j] = f.colors[i]
			}
		}
		masks[i] = m
	}
	a.stats.Pieces = 0
	a.stats.Facets = 0
	ends := make([]int, len(a.order))
	for i, m := range masks {
		for slot := range a.order {
			if ends[slot] > i {
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			key := a.order[slot]
			if !slices.Contains(m, key) {
				continue
			}
			end := i + 1
			for end < len(levels) && sameArea(m, masks[end], key) {
				end++
			}
			ends[slot] = end
			var mesh slab
			var err error
			full := true
			for j, b := range used {
				if b && m[j] != key {
					full = false
					break
				}
			}
			if full {
				mesh = slabMesh([]byte{1}, 1, 1, 1)
			} else {
				mesh, err = a.paths.solid(m, key)
				if err != nil {
					return fmt.Errorf("第 %d 层 %c 材料：%w", i+1, key, err)
				}
			}
			lo, hi := float64(z[i])/100, float64(z[end])/100
			if err = write(mesh, slot+1, fmt.Sprintf("Z %.2f–%.2f mm", lo, hi), lo, hi, full); err != nil {
				return err
			}
			a.stats.Facets += len(mesh.tri)
			a.stats.Pieces++
		}
	}
	return nil
}
func sameArea(a, b []byte, key byte) bool {
	for i, x := range a {
		if (x == key) != (b[i] == key) {
			return false
		}
	}
	return true
}

func (a *engraving) configure(p PrintPlan, s map[string]any) {
	// 在本机预设完整匹配时，保留厂商的启动、加热、切换材料和结束模板。
	// 这些是由切片器展开的原厂模板，模型中没有预先切好的可执行打印路径。
	for k, v := range installedMachine() {
		if _, ok := s[k]; !ok {
			s[k] = v
		}
	}
	n := len(a.materials)
	for k, x := range s {
		if row, ok := x.([]string); ok {
			if len(row) == 7 {
				s[k] = row[:n]
			}
			if len(row) == 9 {
				s[k] = row[:n+2]
			}
		}
	}
	row := func(defaultValue, gold string) []string {
		list := make([]string, n)
		for j := range list {
			list[j] = defaultValue
			if a.order[j] == 'G' {
				list[j] = gold
			}
		}
		return list
	}
	rgb := make([]string, n)
	for j, f := range a.materials {
		rgb[j] = f.Hex
	}
	s["filament_colour"] = rgb
	s["name"] = "P3C Vector Relief"
	s["wipe_tower_x"] = []string{"82"}
	s["wipe_tower_y"] = []string{strconv.Itoa(int(math.Ceil(p.short() + 17)))}
	// 该版本使用 zig-zag 枚举值。全局与分段均用实心填充，避免薄层露底。
	s["sparse_infill_density"] = "100%"
	s["sparse_infill_pattern"] = "zig-zag"
	s["filament_settings_id"] = row("Bambu PLA Palette @BBL P3C 0.4 nozzle", silkProfile)
	s["filament_vendor"] = row("Bambu Lab", "Bambu Lab")
	s["filament_ids"] = row("GFA20", "GFA06")
	s["filament_density"] = row("1.26", "1.27")
	s["filament_max_volumetric_speed"] = row("15", "12")
	s["filament_prime_volume"] = row("30", "35")
	s["filament_change_length_nc"] = row("0", "0")
	// 匹配本机两种 P3C 耗材的回抽与擦拭参数，避免通用配置的回抽量影响碎色区域。
	s["filament_retraction_length"] = row("0.4", "0.4")
	s["filament_wipe"] = row("1", "1")
	s["filament_wipe_distance"] = row("1", "1")
	s["filament_z_hop_types"] = row("Spiral Lift", "Spiral Lift")
	s["filament_flush_temp"] = row("0", "200")
	s["fan_max_speed"] = row("100", "100")
	s["fan_min_speed"] = row("100", "100")
	s["close_fan_the_first_x_layers"] = row("1", "1")
	s["slow_down_layer_time"] = row("10", "10")
	s["slow_down_min_speed"] = row("20", "20")
	s["skirt_loops"] = "1"
	s["skirt_distance"] = "2"
	if row, ok := s["different_settings_to_system"].([]string); ok && len(row) > 0 {
		row[0] += ";resolution;infill_wall_overlap;outer_wall_line_width;top_surface_line_width;internal_solid_infill_line_width;top_surface_pattern;infill_direction;reduce_crossing_wall;skirt_loops;skirt_distance;min_bead_width;min_feature_size;wall_transition_length;wall_transition_filter_deviation"
	}
	s["nozzle_temperature"] = row("220", "230")
	s["nozzle_temperature_initial_layer"] = row("220", "230")
	s["nozzle_temperature_range_high"] = row("230", "240")
	s["filament_prime_tower_speed_factor_curve"] = row("0.5,1", "0.5,1")
	s["wall_generator"] = "arachne"
	// 内部实心区适度加宽，外轮廓保留 .4 mm。允许 Arachne 在尖角收窄，
	// 降低眼角、发丝和飘带在多色交界处断开的概率。
	s["resolution"] = "0.01"
	s["min_bead_width"] = "75%"
	s["min_feature_size"] = "17%"
	s["wall_transition_length"] = "60%"
	s["wall_transition_filter_deviation"] = "20%"
	s["infill_wall_overlap"] = "22%"
	s["outer_wall_line_width"] = "0.4"
	s["top_surface_line_width"] = "0.4"
	s["internal_solid_infill_line_width"] = "0.52"
	s["initial_layer_line_width"] = "0.5"
	s["top_surface_pattern"] = "monotonicline"
	s["top_shell_layers"] = strconv.Itoa(2 + len(p.Steps))
	s["infill_direction"] = "45"
	if a.evenSkin {
		// 这两幅竖版年画的鼻梁和下巴使用连续的同色区，横纵交替可减少斜向短线的接缝。
		s["infill_direction"] = "90"
		// 不同叠层的唇内白料轮廓不同，按实际切片选择能连续覆盖短线的顶面线宽。
		if a.fineFaceFill && p.Layers == 5 {
			s["top_surface_line_width"] = "0.38"
		}
		if a.fineFaceFill && p.Layers == 10 {
			s["top_surface_line_width"] = "0.42"
			// 上方白发人物的黄色薄层会被识别成狭窄区。保留等距走线，减少鼻梁和下巴处的缺口。
			s["internal_solid_infill_line_width"] = "0.46"
			s["detect_narrow_internal_solid_infill"] = "0"
			if settings, ok := s["different_settings_to_system"].([]string); ok && len(settings) > 0 {
				settings[0] += ";detect_narrow_internal_solid_infill"
			}
		}
	}
	modified := func(k, v string) {
		s[k] = v
		if row, ok := s["different_settings_to_system"].([]string); ok && len(row) > 0 && !slices.Contains(strings.Split(row[0], ";"), k) {
			row[0] += ";" + k
		}
	}
	// 通用人像保留原有填充参数，调整细发丝尖角的过渡。关闭优化时保持原切片设置。
	if m := a.portrait; m != nil && m.changed {
		modified("wall_transition_angle", "20")
		// 十层有更多相邻的窄色块。减小平面路径的简化公差，避免细小闭环在中间层消失。
		if p.Layers == 10 {
			s["resolution"] = "0.005"
		}
	}
	// 只在按原比例验证过的年画和对应试样使用发丝工艺。细线和填充交界处减少露底。
	if a.hairLayout == 1 || a.hairLayout == 2 {
		modified("detect_narrow_internal_solid_infill", "0")
		s["internal_solid_infill_line_width"] = "0.44"
		s["infill_wall_overlap"] = "30%"
		if a.hairLayout == 1 && p.Layers == 5 || a.hairLayout == 2 && p.Layers == 10 {
			s["internal_solid_infill_line_width"] = "0.42"
			s["infill_wall_overlap"] = "28%"
		}
		if a.hairLayout == 2 && p.Layers == 10 {
			modified("wall_transition_angle", "20")
		}
	}
	s["reduce_crossing_wall"] = "0"
}
