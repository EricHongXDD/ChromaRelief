package studio

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strings"
)

type Vec [3]float64
type Profile struct {
	Name   string
	Brand  string
	Source string
	Height float64
	E      Vec
	K      Vec
}

func (p Profile) valid() bool {
	for i, e := range p.E {
		if e < 0 || e > 1 || math.IsNaN(e) || p.K[i] <= 0 || p.K[i] > 200 || math.IsNaN(p.K[i]) {
			return false
		}
	}
	return p.Height >= 0 && p.Height <= 2
}

type channel struct {
	E, K []*float64
	Name string `json:"color_name"`
}
type spec struct {
	Height float64 `json:"layer_height_mm"`
}
type archiveData struct {
	Name    string `json:"material_name"`
	Brand   string
	Kind    string
	File    string                       `json:"stage_a_params_file"`
	Params  struct{ Channels []channel } `json:"parameters"`
	Source  struct{ Spec spec }
	Summary spec                       `json:"material_summary"`
	Runs    []struct{ Params channel } `json:"verification_runs"`
}
type Imports struct {
	Profiles []Profile
	Warnings []string
}

func cleanJSON(buf []byte) []byte { return bytes.TrimPrefix(buf, []byte{0xef, 0xbb, 0xbf}) }

func readArchive(name string, buf []byte) (Imports, error) {
	var out Imports
	docs := map[string]archiveData{}
	var keys []string
	parse := func(key string, b []byte) {
		var a archiveData
		if json.Unmarshal(cleanJSON(b), &a) != nil {
			if strings.EqualFold(path.Base(key), "material.json") || strings.Contains(strings.ToLower(key), "stage_a") || !strings.HasSuffix(strings.ToLower(name), ".zip") {
				out.Warnings = append(out.Warnings, key+" 不是有效的档案 JSON")
			}
			return
		}
		if a.File != "" || len(a.Params.Channels) > 0 || len(a.Runs) > 0 || a.Kind == "lumina_stage_a_material" {
			if _, ok := docs[key]; ok {
				out.Warnings = append(out.Warnings, "同名文件已跳过 "+key)
				return
			}
			docs[key] = a
			keys = append(keys, key)
		}
	}
	if len(buf) > 3 && string(buf[:2]) == "PK" {
		z, err := zip.NewReader(bytes.NewReader(buf), int64(len(buf)))
		if err != nil {
			return out, errors.New("无法打开 ZIP，请确认是未加密的 Lumina 耗材导出包")
		}
		if len(z.File) > 4096 {
			return out, errors.New("文件过多，请分批导出")
		}
		// 在内存中读取，保留包内目录关系，不释放文件到磁盘。
		left := int64(64 << 20)
		for _, f := range z.File {
			key := path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
			if !strings.HasSuffix(strings.ToLower(key), ".json") || strings.HasPrefix(key, "../") || path.IsAbs(key) || strings.HasPrefix(key, "__MACOSX/") {
				continue
			}
			if f.UncompressedSize64 > uint64(left) {
				return out, errors.New("包内 JSON 合计超过 64 MB")
			}
			r, er := f.Open()
			if er != nil {
				return out, er
			}
			data, er := io.ReadAll(io.LimitReader(r, left+1))
			r.Close()
			left -= int64(len(data))
			if er != nil || left < 0 {
				return out, errors.New("压缩包数据损坏或体积超限")
			}
			parse(key, data)
		}
	} else {
		parse(name, buf)
	}
	used := map[string]bool{}
	add := func(m archiveData, a archiveData, key string, solo bool) {
		var c channel
		switch {
		case len(a.Params.Channels) == 1:
			c = a.Params.Channels[0]
		case len(a.Params.Channels) > 1:
			out.Warnings = append(out.Warnings, key+" 包含多个通道，需要单卷耗材档案")
			return
		case len(m.Runs) == 1 && solo:
			c = m.Runs[0].Params
		default:
			out.Warnings = append(out.Warnings, key+" 缺少唯一的拟合参数，请使用完整 ZIP")
			return
		}
		p := Profile{Name: m.Name, Brand: m.Brand, Source: key, Height: m.Summary.Height}
		if p.Name == "" {
			p.Name = c.Name
		}
		if p.Name == "" {
			p.Name = path.Base(key)
		}
		if p.Height == 0 {
			p.Height = a.Source.Spec.Height
		}
		if len(c.E) == 3 && len(c.K) == 3 {
			for i := range p.K {
				if c.E[i] != nil && c.K[i] != nil {
					p.E[i] = *c.E[i]
					p.K[i] = *c.K[i]
				}
			}
		}
		if !p.valid() {
			out.Warnings = append(out.Warnings, key+" 的 E、k 或层高无效")
			return
		}
		out.Profiles = append(out.Profiles, p)
	}
	// 优先使用档案引用的最终参数。多次复验的档案不擅自选某一次。
	for _, key := range keys {
		m := docs[key]
		if len(m.Params.Channels) > 0 {
			continue
		}
		ref := m.File
		if ref == "" {
			ref = "stage_A_parameters.json"
		}
		k := path.Join(path.Dir(key), strings.ReplaceAll(ref, "\\", "/"))
		if a, ok := docs[k]; ok {
			used[k] = true
			add(m, a, key, false)
		} else {
			add(m, archiveData{}, key, true)
		}
	}
	for _, key := range keys {
		if !used[key] && len(docs[key].Params.Channels) > 0 {
			add(docs[key], docs[key], key, false)
		}
	}
	if len(out.Profiles) == 0 {
		if len(out.Warnings) > 0 {
			return out, fmt.Errorf("%s", out.Warnings[0])
		}
		return out, errors.New("未找到 E、k 参数。请导入 Lumina 耗材库导出的 ZIP 或单卷 stage_A_parameters.json，梯度卡 Kit 与传统 LUT 不适用")
	}
	return out, nil
}
