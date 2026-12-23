package studio

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Codes 是分析结果中每像素三或五字节层序。全 1 表示透明区域。
type PrintPlan struct {
	W, H, Layers, Base int
	Height, Long       float64
	Down               bool
	IDs                []int
	Codes              []byte
	Preview            []byte
	Tops, Mask         []byte
	Steps              []int
	Accent             *int
	art                *engraving
}

func (p PrintPlan) validate() error {
	if p.art != nil {
		return p.art.validate(p)
	}
	if p.W < 1 || p.H < 1 || p.W > 1024 || p.H > 1024 || len(p.Codes) != codeBytes(p.Layers)*p.W*p.H || len(p.Preview) != 3*p.W*p.H {
		return errors.New("尺寸与预览数据不匹配，请重新选色")
	}
	if p.Long < 15 || p.Long > 210 || p.Base < 0 || p.Base > 60 || p.Layers < 3 || p.Layers > 10 || !slices.Contains([]float64{.08, .10, .12, .16, .20}, p.Height) {
		return errors.New("请检查长边、层数与层高，0.4 mm 喷嘴的导出层高请选 0.08～0.20 mm")
	}
	if p.Long*float64(min(p.W, p.H))/float64(max(p.W, p.H)) > 120.00001 {
		return errors.New("为七色擦料塔留出空间，请缩小长边，让短边不超过 120 mm")
	}
	if p.Long/float64(max(p.W, p.H)) < .399999 {
		return errors.New("网格过细，请切换到按打印尺寸分析")
	}
	if len(p.IDs) != 7 {
		return errors.New("需要七个耗材槽")
	}
	if p.relief() && (len(p.Tops) != p.W*p.H || p.Down || p.Base != 2 || p.Height != .08) {
		return errors.New("浮雕使用两层 0.20 mm 白底，朝上以 0.08 mm 叠色")
	}
	if p.Accent != nil && (!p.relief() || *p.Accent == 1 || *p.Accent != p.IDs[6] || len(p.Mask) != p.W*p.H) {
		return errors.New("装饰色或区域与槽位不符")
	}
	var table schedule
	if len(p.Steps) > 0 {
		var err error
		table, err = parseSchedule(p.Steps, p.Tops, p.Layers)
		if err != nil {
			return err
		}
	}
	var used [10]bool
	for _, id := range p.IDs {
		if id < 0 || id > goldID || id == goldID && p.Accent == nil || used[id] {
			return errors.New("无效的耗材槽")
		}
		used[id] = true
	}
	if p.Base > 0 && !used[1] {
		return errors.New("打印白背板需包含棉花白，请勾选必选棉花白后重新选色")
	}
	for i := 0; i < p.W*p.H; i++ {
		if p.relief() && (int(p.Tops[i]) < p.Layers || p.Tops[i] > 70) {
			return errors.New("区域高度超出可打印区间")
		}
		code, blank := p.recipe(i)
		if blank {
			if !used[1] {
				return errors.New("透明位置需使用白料填充，请勾选必选棉花白")
			}
			continue
		}
		depth := p.Layers
		if len(p.Steps) > 0 {
			b := table.bands[p.Tops[i]]
			depth = b.end - b.start
		}
		for range depth {
			if code&15 > goldID || !used[code&15] || p.Accent != nil && ((int(code&15) == *p.Accent) != (p.Mask[i] != 0)) {
				return errors.New("配方与选中耗材不一致")
			}
			code >>= 4
		}
		if code != 0 {
			return errors.New("层数与配方不一致")
		}
	}
	return nil
}

type part struct {
	ID, Slot, Count int
	Name            string
}

func (p PrintPlan) label(slot int) string {
	if p.art != nil {
		return fmt.Sprintf("%02d %s", slot, p.art.materials[slot-1].Name)
	}
	f := material(p.IDs[slot-1])
	return fmt.Sprintf("%02d %s %s", slot, f.Name, f.ID)
}
func num(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }
func (p PrintPlan) mesh(ctx context.Context, out *bytes.Buffer) (parts []part, err error) {
	size := p.Long / float64(max(p.W, p.H))
	width, height := float64(p.W)*size, float64(p.H)*size
	faces := 0
	write := func(m slab, slot int, desc string, z0, z1 float64, base bool) error {
		if len(m.tri) == 0 {
			return nil
		}
		faces += len(m.tri)
		if faces > 4500000 {
			return errors.New("网格超过 450 万面，请缩小长边或增大网格后再试")
		}
		id := len(parts) + 1
		parts = append(parts, part{id, slot, len(m.tri), p.label(slot) + " · " + desc})
		fmt.Fprintf(out, "<object id=\"%d\" type=\"model\"><mesh><vertices>\n", id)
		dx, dy := size, size
		if p.art != nil {
			dx = width / float64(p.W*subpixel)
			dy = height / float64(p.H*subpixel)
		}
		if base {
			dx = width
			dy = height
		}
		a, b := num(z0), num(z1)
		for _, v := range m.xy {
			x, y := num(float64(v.x)*dx-width/2), num(float64(v.y)*dy-height/2)
			for _, z := range []string{a, b} {
				out.WriteString("<vertex x=\"" + x + "\" y=\"" + y + "\" z=\"" + z + "\"/>\n")
			}
		}
		out.WriteString("</vertices><triangles>\n")
		for _, t := range m.tri {
			out.WriteString("<triangle v1=\"" + strconv.Itoa(t[0]) + "\" v2=\"" + strconv.Itoa(t[1]) + "\" v3=\"" + strconv.Itoa(t[2]) + "\"/>\n")
		}
		out.WriteString("</triangles></mesh></object>\n")
		return nil
	}
	if p.art != nil {
		err = p.art.extrude(ctx, p, write)
		return
	}
	if p.Base > 0 {
		start := 0
		if p.Down {
			start = p.Layers
		}
		err = write(slabMesh([]byte{1}, 1, 1, 1), slices.Index(p.IDs, 1)+1, "白色背板", float64(start)*p.Height, float64(start)*p.Height+p.baseMM(), true)
		if err != nil {
			return
		}
	}
	count := p.count()
	offset := 0
	for l := 0; l < count; l++ {
		z := float64(l) * p.Height
		if !p.Down {
			z += p.baseMM()
		}
		thickness := p.Height
		if len(p.Steps) > 0 {
			z = p.baseMM() + float64(offset)/100
			thickness = float64(p.Steps[l]) / 100
			offset += p.Steps[l]
		}
		mask := p.raster(l)
		for i, id := range p.IDs {
			if err = ctx.Err(); err != nil {
				return
			}
			if !bytes.Contains(mask, []byte{byte(id)}) {
				continue
			}
			err = write(slabMesh(mask, p.W, p.H, byte(id)), i+1, fmt.Sprintf("彩色层 %02d", l+1), z, z+thickness, false)
			if err != nil {
				return
			}
		}
	}
	return
}

func repeat(s string) []string { return []string{s, s, s, s, s, s, s} }
func (p PrintPlan) settings() []byte {
	var colors []string
	for _, id := range p.IDs {
		colors = append(colors, material(id).Hex)
	}
	h := strconv.FormatFloat(p.Height, 'f', -1, 64)
	proc := "0.08mm High Quality @BBL P3C"
	if p.Height >= .12 {
		proc = fmt.Sprintf("%.2fmm High Quality @BBL P3C", p.Height)
	}
	obj := map[string]any{
		"printer_model": "Bambu Lab P3C", "printer_variant": "0.4", "printer_settings_id": "Bambu Lab P3C 0.4 nozzle",
		"print_compatible_printers": []string{"Bambu Lab P3C 0.4 nozzle"},
		"print_settings_id":         proc, "version": "02.09.02.65", "from": "project", "name": "P3C Seven",
		"nozzle_diameter": []string{"0.4"}, "nozzle_volume_type": []string{"Standard"}, "extruder_type": []string{"Direct Drive"},
		"printable_area": []string{"0x0", "256x0", "256x256", "0x256"}, "printable_height": "260", "bed_exclude_area": []string{},
		"extruder_max_nozzle_count": []string{"7"}, "handle_hotend_as_extruder": "1",
		"filament_settings_id": repeat("Generic PLA @BBL P3C"), "filament_ids": repeat("GFL99"),
		"filament_type": repeat("PLA"), "filament_diameter": repeat("1.75"), "filament_colour": colors,
		"filament_map": repeat("1"), "filament_colour_type": repeat("1"),
		"filament_is_support": repeat("0"), "filament_soluble": repeat("0"),
		"filament_density": repeat("1.24"), "filament_flow_ratio": repeat("0.98"),
		"filament_max_volumetric_speed": repeat("12"), "filament_cost": repeat("0"),
		"filament_vendor": repeat("Generic"), "filament_multi_colour": repeat(""),
		"inherits_group": make([]string, 9),
		"layer_height":   h, "initial_layer_print_height": h, "initial_layer_line_width": "0.4", "line_width": "0.4",
		"elefant_foot_compensation": "0", "wall_generator": "arachne", "wall_loops": "1", "sparse_infill_density": "15%",
		"sparse_infill_pattern": "rectilinear", "top_shell_layers": strconv.Itoa(p.Base + p.Layers), "bottom_shell_layers": "3",
		"enable_support": "0", "enable_prime_tower": "1", "prime_tower_width": "100", "wipe_tower_x": []string{"70"}, "wipe_tower_y": []string{"142"},
		"prime_tower_line_width": "0.8", "prime_tower_side_scrape": "1", "prime_tower_line_ironing": "0",
		"flush_into_infill": "0", "flush_into_objects": "0", "brim_type": "no_brim",
		"different_settings_to_system": []string{"layer_height;initial_layer_print_height;initial_layer_line_width;line_width;elefant_foot_compensation;wall_generator;wall_loops;sparse_infill_density;sparse_infill_pattern;top_shell_layers;bottom_shell_layers;enable_support;enable_prime_tower;prime_tower_width;flush_into_infill;flush_into_objects;brim_type", "", "", "", "", "", "", "", ""},
	}
	// 七个槽都要有参数，尤其是首个出料槽可能并非 1 号。换头指令由安装的机型预设提供。
	for key, value := range map[string]string{
		"nozzle_temperature": "220", "nozzle_temperature_initial_layer": "220", "nozzle_temperature_range_low": "190", "nozzle_temperature_range_high": "240",
		"hot_plate_temp": "55", "hot_plate_temp_initial_layer": "55", "textured_plate_temp": "55", "textured_plate_temp_initial_layer": "55",
		"filament_start_gcode": "", "filament_end_gcode": "",
		"filament_change_length": "0", "filament_change_length_nc": "14", "filament_flush_temp": "0", "filament_flush_temp_fast": "0", "filament_flush_volumetric_speed": "0",
		"filament_minimal_purge_on_wipe_tower": "15", "filament_prime_tower_speed_factor_curve": "", "filament_prime_volume": "45", "filament_prime_volume_nc": "60",
		"filament_ramming_travel_time": "0", "filament_ramming_travel_time_nc": "0", "filament_ramming_volumetric_speed": "-1", "filament_ramming_volumetric_speed_nc": "-1",
		"filament_retract_length_nc": "14", "filament_retract_length_toolchange": "nil", "filament_retract_restart_extra_toolchange": "nil",
		"filament_tower_interface_pre_extrusion_dist": "10", "filament_tower_interface_pre_extrusion_length": "0", "filament_tower_interface_print_temp": "-1",
		"filament_tower_interface_purge_volume": "20", "filament_tower_ironing_area": "4",
	} {
		obj[key] = repeat(value)
	}
	if p.relief() {
		obj["initial_layer_print_height"] = "0.2"
		obj["top_shell_layers"] = "3"
		// 在 P3C 浮雕中明确写入本机 0.08 mm 高质量预设的运动参数，避免命令行切片回退到通用默认值。
		data, err := assets.ReadFile("recipes/p3c-motion.json")
		if err != nil {
			panic(err)
		}
		var motion map[string]any
		if err := json.Unmarshal(data, &motion); err != nil {
			panic(err)
		}
		for key, v := range motion {
			obj[key] = v
		}
	}
	if p.art != nil {
		p.art.configure(p, obj)
	} else if p.Accent != nil && *p.Accent == goldID {
		// 库存模式也用同一份金料预设，保留前六个槽位原有的 PLA 设置。
		for k, v := range map[string]string{
			"filament_settings_id": silkProfile, "filament_ids": "GFA06", "filament_vendor": "Bambu Lab",
			"filament_density": "1.27", "filament_prime_volume": "35", "filament_flush_temp": "200",
			"filament_change_length_nc": "0", "filament_prime_tower_speed_factor_curve": "0.5,1",
			"nozzle_temperature": "230", "nozzle_temperature_initial_layer": "230",
		} {
			obj[k].([]string)[6] = v
		}
	}
	data, _ := json.MarshalIndent(obj, "", "  ")
	return data
}

const header = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
const modelTag = "<model unit=\"millimeter\" xml:lang=\"zh-CN\" xmlns=\"http://schemas.microsoft.com/3dmanufacturing/core/2015/02\" xmlns:BambuStudio=\"http://schemas.bambulab.com/package/2021\" xmlns:p=\"http://schemas.microsoft.com/3dmanufacturing/production/2015/06\" requiredextensions=\"p\">\n"
const identity = "1 0 0 0 1 0 0 0 1 0 0 0"

func (p PrintPlan) structure(parts []part) (string, string) {
	// 竖版整件旋转，短边放在平台前半部，背后留给擦料塔。
	transform := "1 0 0 0 1 0 0 0 1 128 66 0"
	if p.H > p.W {
		transform = "0 1 0 -1 0 0 0 0 1 128 66 0"
	}
	if p.art != nil {
		transform = strings.Replace(transform, "128 66 0", "128 "+num(p.short()/2+8)+" 0", 1)
	}
	var root, cfg strings.Builder
	id := len(parts) + 1
	root.WriteString(header + modelTag + `<metadata name="Application">BambuStudio-02.09.02.65</metadata>
<metadata name="BambuStudio:3mfVersion">1</metadata><metadata name="Title">P3C 七色叠印</metadata><metadata name="Designer">ChromaRelief</metadata><resources>`)
	fmt.Fprintf(&root, "<object id=\"%d\" type=\"model\"><components>", id)
	cfg.WriteString(header + "<config>")
	fmt.Fprintf(&cfg, `<object id="%d"><metadata key="name" value="P3C 七色叠印"/><metadata key="extruder" value="1"/>`, id)
	for i, v := range parts {
		fmt.Fprintf(&root, `<component p:path="/3D/Objects/object_1.model" objectid="%d" transform="%s"/>`, v.ID, identity)
		fmt.Fprintf(&cfg, `<part id="%d" subtype="normal_part"><metadata key="name" value="%s"/><metadata key="source_object_id" value="0"/><metadata key="source_volume_id" value="%d"/><metadata key="extruder" value="%d"/><mesh_stat face_count="%d" edges_fixed="0" degenerate_facets="0" facets_removed="0" facets_reversed="0" backwards_edges="0"/></part>`, v.ID, v.Name, i, v.Slot, v.Count)
	}
	fmt.Fprintf(&root, `</components></object></resources><build><item objectid="%d" transform="%s" printable="1"/></build></model>`, id, transform)
	fmt.Fprintf(&cfg, `</object><plate><metadata key="plater_id" value="1"/><metadata key="plater_name" value="七色叠印"/><metadata key="locked" value="false"/><metadata key="thumbnail_file" value="Metadata/plate_1.png"/><model_instance><metadata key="object_id" value="%d"/><metadata key="instance_id" value="0"/><metadata key="identify_id" value="1"/></model_instance></plate><assemble><assemble_item object_id="%d" instance_id="0" transform="%s" offset="0 0 0"/></assemble></config>`, id, id, transform)
	if p.art != nil {
		return strings.ReplaceAll(root.String(), "P3C 七色叠印", p.art.title), strings.ReplaceAll(cfg.String(), "七色叠印", p.art.title)
	}
	return root.String(), cfg.String()
}
func (p PrintPlan) make3MF(ctx context.Context, w io.Writer) error {
	if e := p.validate(); e != nil {
		return e
	}
	var geo bytes.Buffer
	geo.WriteString(header + modelTag + `<metadata name="BambuStudio:3mfVersion">1</metadata><resources>`)
	parts, e := p.mesh(ctx, &geo)
	if e != nil {
		return e
	}
	geo.WriteString("</resources><build/></model>")
	root, config := p.structure(parts)
	var thumb *image.NRGBA
	if p.art != nil && p.art.lit != nil {
		thumb = p.art.lit
	} else {
		thumb = image.NewNRGBA(image.Rect(0, 0, p.W, p.H))
		for i := 0; i < p.W*p.H; i++ {
			b := p.Preview[3*i:]
			c := color.NRGBA{b[0], b[1], b[2], 255}
			if p.art == nil {
				if _, blank := p.recipe(i); blank {
					c = color.NRGBA{255, 255, 255, 255}
				}
			}
			thumb.SetNRGBA(i%p.W, i/p.W, c)
		}
	}
	var preview bytes.Buffer
	if e := png.Encode(&preview, thumb); e != nil {
		return e
	}
	rel := `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rel-1" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel" Target="/3D/`
	z := zip.NewWriter(w)
	for _, item := range []struct {
		path string
		data []byte
	}{
		{"[Content_Types].xml", []byte(header + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/><Default Extension="config" ContentType="application/octet-stream"/><Default Extension="png" ContentType="image/png"/></Types>`)},
		{"_rels/.rels", []byte(header + rel + `3dmodel.model"/><Relationship Id="rel-2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/thumbnail" Target="/Metadata/plate_1.png"/></Relationships>`)},
		{"3D/3dmodel.model", []byte(root)},
		{"3D/_rels/3dmodel.model.rels", []byte(header + rel + `Objects/object_1.model"/></Relationships>`)},
		{"3D/Objects/object_1.model", geo.Bytes()},
		{"Metadata/plate_1.png", preview.Bytes()},
		{"Metadata/model_settings.config", []byte(config)},
		{"Metadata/project_settings.config", p.settings()},
	} {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		f, e := z.Create(item.path)
		if e != nil {
			return e
		}
		if _, e = f.Write(item.data); e != nil {
			return e
		}
	}
	if p.relief() {
		f, err := z.Create("Metadata/layer_config_ranges.xml")
		if err != nil {
			return err
		}
		if _, err = io.WriteString(f, p.ranges()); err != nil {
			return err
		}
	}
	return z.Close()
}

func WriteStock(ctx context.Context, w io.Writer, payload []byte) error {
	var p PrintPlan
	if len(payload) > 12<<20 || json.Unmarshal(payload, &p) != nil || math.IsNaN(p.Height) {
		return errors.New("无法解析导出参数")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.make3MF(ctx, w)
}
