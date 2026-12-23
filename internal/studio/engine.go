// Package studio 实现离线分色、光学预览、浮雕网格与多材料 3MF 写入。
package studio

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"slices"
)

//go:embed recipes/*
var assets embed.FS

func Stock() json.RawMessage {
	b, _ := assets.ReadFile("recipes/stock.json")
	return b
}

func ReadProfile(name string, data []byte) (Imports, error) {
	if len(data) > 128<<20 {
		return Imports{}, errors.New("单个档案上限 128 MB")
	}
	return readArchive(name, data)
}

func frame(b []byte) (Frame, error) { return previewFrame(b, nil) }

func previewFrame(b []byte, raster *portraitRaster) (Frame, error) {
	var f Frame
	cfg, e := png.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width > 1024 || cfg.Height > 1024 {
		return f, errors.New("图片解码失败或预览边长超过 1024")
	}
	im, e := png.Decode(bytes.NewReader(b))
	if e != nil {
		return f, errors.New("无法解码预览图")
	}
	if raster != nil {
		raster.width = cfg.Width
		raster.rgb = make([]uint32, cfg.Width*cfg.Height)
	}
	table := make(map[uint32]int)
	f.Pixels = make([]int, 0, cfg.Width*cfg.Height)
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			r, g, b, a := im.At(x, y).RGBA()
			if a == 0 {
				if raster != nil {
					raster.rgb[y*cfg.Width+x] = 0xffffff
				}
				f.Pixels = append(f.Pixels, -1)
				continue
			}
			// 半透明边缘按白底合成，完全透明的区域不参与排名。
			v := uint32(65535) - a
			key := (r+v)>>8<<16 | (g+v)>>8<<8 | (b+v)>>8
			if raster != nil {
				raster.rgb[y*cfg.Width+x] = key
			}
			j, ok := table[key]
			if !ok {
				j = len(f.Tones)
				table[key] = j
				f.Tones = append(f.Tones, Tone{Lab: lab(key)})
			}
			f.Tones[j].Count++
			f.Pixels = append(f.Pixels, j)
			f.Count++
		}
	}
	if f.Count == 0 {
		return f, errors.New("图片完全透明，请选择有内容的图片")
	}
	return f, nil
}

// SolveStock 对库存中的七色组合评分，也可仅计算用户选择的组合。
func SolveStock(ctx context.Context, payload []byte) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	var in struct {
		Options
		Image    []byte
		IDs      []int
		Portrait stockPortrait
	}
	if len(payload) > 10<<20 || json.Unmarshal(payload, &in) != nil || in.Layers < 3 || in.Layers > 10 || in.Height < .04 || in.Height > .32 {
		return Result{}, errors.New("请检查图片、层数和层高")
	}
	for i, p := range in.Profiles {
		if p != nil && !p.valid() {
			return Result{}, fmt.Errorf("库存第 %d 卷参数无效", i+1)
		}
	}
	if len(in.IDs) != 0 {
		var used [10]bool
		if len(in.IDs) != 7 {
			return Result{}, errors.New("需要七种耗材")
		}
		for _, j := range in.IDs {
			if j < 0 || j > goldID || j == goldID && in.Accent == nil || used[j] {
				return Result{}, errors.New("无效的耗材组合")
			}
			used[j] = true
		}
	}
	var raster *portraitRaster
	if in.Portrait.EvenSkin || in.Portrait.CleanHair {
		raster = &portraitRaster{}
	}
	f, e := previewFrame(in.Image, raster)
	if e != nil {
		return Result{}, e
	}
	if a := in.Accent; a != nil {
		if *a < 0 || *a > goldID || *a == 1 || len(in.Mask) != len(f.Pixels) || len(in.IDs) > 0 && (in.IDs[6] != *a || !slices.Contains(in.IDs, 1)) {
			return Result{}, errors.New("请核对独立色和分区")
		}
	}
	if len(in.Tops) > 0 {
		cfg, _ := png.DecodeConfig(bytes.NewReader(in.Image))
		in.width = cfg.Width
		if in.Height != .08 || len(in.Tops) != len(f.Pixels) || len(in.Zones) != len(f.Pixels) || len(in.IDs) > 0 && !slices.Contains(in.IDs, 1) {
			return Result{}, errors.New("请检查浮雕高度和分区")
		}
		for i, t := range in.Tops {
			if int(t) < in.Layers || t > 70 || in.Zones[i] > 3 {
				return Result{}, errors.New("无效的区域或高度")
			}
		}
	}
	var view *portraitPreview
	if raster != nil {
		view, e = raster.apply(ctx, &f, in.Options, in.Portrait)
		if e != nil {
			return Result{}, e
		}
	}
	res := solve(ctx, f, in.Options, in.IDs)
	res.Portrait = view
	return res, ctx.Err()
}
