package studio

import (
	"fmt"
	"strings"
)

// 层厚以 0.01 mm 为单位。各高度共用一张层表，不能让同一 Z 的两个区域走不同层高。
type band struct{ start, end int }
type schedule struct {
	steps []int
	bands [71]band
}

func planLayers(o Options, f Frame) schedule {
	var boundary, fine [71]bool
	maxTop := 0
	for i, v := range o.Tops {
		t := int(v)
		lo := t - o.Layers
		maxTop = max(t, maxTop)
		boundary[t], boundary[lo] = true, true
		if o.Zones[i] == 1 && f.Pixels[i] >= 0 && (o.Accent == nil || o.Mask[i] == 0) {
			for j := lo; j < t; j++ {
				fine[j] = true
			}
		}
	}
	var steps []int
	for start := 0; start < maxTop; {
		end := start + 1
		for end < maxTop && !boundary[end] && fine[end] == fine[start] {
			end++
		}
		// 5 个薄层精确对应 2 个厚层，余量仍用薄层，不移动任何顶面和配方起点。
		n := end - start
		if !fine[start] {
			if start > 0 && fine[start-1] {
				for n%5 != 0 {
					steps = append(steps, 8)
					n--
				}
			}
			for n >= 5 {
				steps = append(steps, 20, 20)
				n -= 5
			}
		}
		for range n {
			steps = append(steps, 8)
		}
		start = end
	}
	s, _ := parseSchedule(steps, o.Tops, o.Layers)
	return s
}

// 在导出端重新核对所有台阶，不信任界面发来的层表或配方长度。
func parseSchedule(steps []int, tops []byte, depth int) (schedule, error) {
	s := schedule{steps: steps}
	if len(steps) > 70 || len(tops) == 0 {
		return s, fmt.Errorf("无效的分段层高")
	}
	pos := map[int]int{0: 0}
	z := 0
	for j, h := range steps {
		if h != 8 && h != 20 {
			return s, fmt.Errorf("层高只支持 0.08 或 0.20 mm")
		}
		z += h
		pos[z] = j + 1
	}
	maxTop := 0
	for _, v := range tops {
		t := int(v)
		if t < depth || t > 70 {
			return s, fmt.Errorf("区域高度超出范围")
		}
		if s.bands[t].end > 0 {
			continue
		}
		a, ok := pos[(t-depth)*8]
		b, ok2 := pos[t*8]
		if !ok || !ok2 || b <= a || b-a > depth {
			return s, fmt.Errorf("配方与分段边界不一致，请重新分析")
		}
		s.bands[t] = band{a, b}
		maxTop = max(maxTop, t)
	}
	if z != maxTop*8 {
		return s, fmt.Errorf("总高度与分段不一致")
	}
	return s, nil
}

func (p PrintPlan) stepList() []int {
	if len(p.Steps) > 0 {
		return p.Steps
	}
	steps := make([]int, p.count())
	for i := range steps {
		steps[i] = 8
	}
	return steps
}

func (p PrintPlan) ranges() string {
	var b strings.Builder
	b.WriteString(header + `<objects><object id="1">` + "\n")
	steps := append([]int{20, 20}, p.stepList()...)
	for i, z := 0, 0; i < len(steps); {
		j := i + 1
		for j < len(steps) && steps[j] == steps[i] {
			j++
		}
		end := z + (j-i)*steps[i]
		fmt.Fprintf(&b, ` <range min_z="%s" max_z="%s"><option opt_key="layer_height">%s</option><option opt_key="sparse_infill_density">100%%</option>`, num(float64(z)/100), num(float64(end)/100), num(float64(steps[i])/100))
		if p.art != nil {
			// 同层仍按耗材流量上限限速，最后的金色外壁与顶面单独降速。
			set := func(k string, v int) { fmt.Fprintf(&b, `<option opt_key="%s">%d,%d,%d</option>`, k, v, v, v) }
			if z >= 200 {
				set("top_surface_speed", 60)
				set("outer_wall_speed", 55)
			} else {
				wall := 100
				if steps[i] == 8 {
					wall = 115
				}
				set("outer_wall_speed", wall)
				set("internal_solid_infill_speed", 220)
			}
		}
		b.WriteString("</range>\n")
		z = end
		i = j
	}
	b.WriteString("</object></objects>")
	return b.String()
}

// 配方求解后再检查整张截面。若连续五层逐点用料相同，保留两道厚层即可。
// 这一步不跨越顶面或彩色配方起点，不改变各点的用料厚度。
func (a *adaptiveFrame) collapse(r *Result) {
	steps := a.plan.steps
	if len(r.Pixels) == 0 || len(steps) < 5 {
		return
	}
	cut := make([]bool, len(steps)+1)
	for _, g := range a.groups {
		cut[g.window.start] = true
		cut[g.window.end] = true
	}
	for _, v := range a.tops {
		b := a.plan.bands[v]
		cut[b.start] = true
		cut[b.end] = true
	}
	stride := 5 + codeBytes(a.depth)
	for p, t := range a.tops {
		if a.frame.Pixels[p] < 0 {
			continue
		}
		b := a.plan.bands[t]
		var code uint64
		for _, v := range r.Pixels[p*stride+3 : (p+1)*stride-2] {
			code = code<<8 | uint64(v)
		}
		for i := b.end - 1; i > b.start; i-- {
			if code&15 != (code>>4)&15 {
				cut[i] = true
			}
			code >>= 4
		}
	}
	drop := make([]bool, len(steps))
	var merged []int
	for i := 0; i < len(steps); {
		j := i + 1
		for j < len(steps) && !cut[j] && steps[j] == steps[i] {
			j++
		}
		if steps[i] == 8 {
			for j-i >= 5 {
				merged = append(merged, 20, 20)
				drop[i+2], drop[i+3], drop[i+4] = true, true, true
				i += 5
			}
		}
		merged = append(merged, steps[i:j]...)
		i = j
	}
	if len(merged) == len(steps) {
		return
	}
	for p, t := range a.tops {
		row := r.Pixels[p*stride+3 : (p+1)*stride-2]
		var old, next uint64
		for _, v := range row {
			old = old<<8 | uint64(v)
		}
		b := a.plan.bands[t]
		for k := b.start; k < b.end; k++ {
			if !drop[k] {
				next = next<<4 | (old>>(4*(b.end-1-k)))&15
			}
		}
		for k := len(row) - 1; k >= 0; k-- {
			row[k] = byte(next)
			next >>= 8
		}
	}
	r.Steps = merged
}
