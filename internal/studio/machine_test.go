package studio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStockTemplateOnly(t *testing.T) {
	if systemMachine("") != nil || systemMachine(".") != nil {
		t.Fatal("不得读取相对路径下的机型模板")
	}
	dir := t.TempDir()
	if systemMachine(dir) != nil {
		t.Fatal("缺失模板不应被加载")
	}
	for _, spec := range systemPresets {
		if e := os.WriteFile(filepath.Join(dir, spec.name+".json"), []byte("{}"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if systemMachine(dir) != nil {
		t.Fatal("未匹配的文件不能用作系统模板")
	}
}
func TestStockMachineExport(t *testing.T) {
	m := installedMachine()
	if m == nil {
		t.Skip("本机没有匹配版本的 P3C 系统预设")
	}
	art := &engraving{materials: officialSet, order: paletteOrder}
	p := PrintPlan{W: 320, H: 450, Long: 240, Base: 2, Height: .08, Steps: testStyle().book().steps[2:], art: art}
	var s map[string]any
	if e := json.Unmarshal(p.settings(), &s); e != nil {
		t.Fatal(e)
	}
	if s["extruder_variant_list"] != nil || s["printer_settings_id"] != machineName || s["from"] != "project" {
		t.Fatal("机型或预设来源不符")
	}
	for _, k := range []string{"machine_start_gcode", "layer_change_gcode", "change_filament_gcode", "time_lapse_gcode", "machine_end_gcode"} {
		if v, ok := m[k].(string); !ok || v == "" || v != s[k] {
			t.Fatal("原厂模板未原样保留", k)
		}
	}
	var legacy map[string]any
	p.art = nil
	if e := json.Unmarshal(p.settings(), &legacy); e != nil {
		t.Fatal(e)
	}
	if _, ok := legacy["machine_start_gcode"]; ok {
		t.Fatal("库存模式不应更换机型设置")
	}
}
