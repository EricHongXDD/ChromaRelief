package studio

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// 只读本机 Bambu Studio 02.09.02.65 已校验的 P3C 0.4 mm 系统预设。
// 每一份都核对全文件摘要，不读取用户自定义预设、导入项目或下载目录中的指令。
// 不同版本或缺少文件时保留机型引用，交由 Bambu Studio 选择本机系统预设。
const machineName = "Bambu Lab P3C 0.4 nozzle"

var systemPresets = [...]struct{ name, digest string }{
	{"fdm_machine_common", "402718c005c067e4aafe1fd74cc5a27750996043e20fc908331e91ab2c1b2687"},
	{"fdm_bbl_3dp_001_common", "fbd643afb4888fcd4b88db84b85f74a3729c15253e8d5f8e56bbb4b2c4eb99b4"},
	{machineName, "a1af0682e6909e016daa6904068413189a2bbf58ecf977e581ea26f0578eacf6"},
	{machineName + " template machine_start_gcode", "8b4f8c03ccba3522d1c53f53f641dbc406d30b1ae91fc03dd333e225fa3b50ef"},
	{machineName + " template machine_end_gcode", "36e6289421fe1e00879cffa2f1d5aae638c9516c48f65dcef79666b02026a564"},
	{machineName + " template layer_change_gcode", "2edee023dc9d502d369b102e366adc95f4020edc009496b091a39cb87521bb60"},
	{machineName + " template change_filament_gcode", "160d6823f7da8f1b9c09e754599a383607376f6aaad40f263576ff4851bbdb45"},
	{machineName + " template time_lapse_gcode", "60b15ee1fe19a3eb1c24439ba217f570a95ccf66202363077ef4c86d624237bf"},
}

func systemMachine(root string) map[string]any {
	if !filepath.IsAbs(root) {
		return nil
	}
	machine := map[string]any{}
	for _, spec := range systemPresets {
		path := filepath.Join(root, spec.name+".json")
		if st, e := os.Stat(path); e != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
			return nil
		}
		blob, e := os.ReadFile(path)
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(blob)) != spec.digest {
			return nil
		}
		var section map[string]any
		if json.Unmarshal(cleanJSON(blob), &section) != nil {
			return nil
		}
		if spec.name == machineName && (section["name"] != machineName || section["from"] != "system" || section["setting_id"] != "GM065") {
			return nil
		}
		for k, v := range section {
			switch k {
			case "name", "from", "type", "instantiation", "inherits", "include", "setting_id":
				continue
			case "extruder_variant_list":
				// 系统清单还列出高流量和 TPU 喷头，直接放入仅标准喷头的项目会使本版切片器拒绝解析。
				continue
			}
			machine[k] = v
		}
	}
	if machine["printer_model"] != "Bambu Lab P3C" || machine["printer_variant"] != "0.4" {
		return nil
	}
	machine["printer_settings_id"] = machineName
	return machine
}

var installedMachine = sync.OnceValue(func() map[string]any {
	root := os.Getenv("ProgramFiles")
	if !filepath.IsAbs(root) {
		return nil
	}
	return systemMachine(filepath.Join(root, "Bambu Studio", "resources", "profiles", "BBL", "machine"))
})
