package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// 从实际建模的各列层序生成带透视、旋转和色温偏差的测试输入。
func cardFixture(t *testing.T, id int) ([]byte, printStyle) {
	t.Helper()
	p, err := calibrationPlan(id)
	if err != nil {
		t.Fatal(err)
	}
	o, steps, _, _ := cardLayout(id)
	o.Profiles = testStyle().Profiles
	o.Profiles[4].E = Vec{1, 1, 1}
	colors := make([]color.RGBA, len(p.art.inks))
	for k, ink := range p.art.inks {
		if k == 0 {
			continue
		}
		s := ink.colors
		v := Vec{1, 1, 1}
		if s[0] == 'K' {
			v = o.Profiles[3].E
		}
		if id < 5 {
			for i := 6; i < len(s); i++ {
				f := o.Profiles[id]
				for ch, e := range f.E {
					v[ch] = e + (v[ch]-e)*math.Exp(-.08*f.K[ch])
				}
			}
		} else if len(s) > 6 {
			rgb := o.reflectance(steps, s)
			v = rgbLinear(rgb)
			v[0] = linear(min(255, (rgb>>16)+12))
		}
		rgb := srgb(Vec{.72 * v[0], .76 * v[1], .65 * v[2]})
		colors[k] = color.RGBA{byte(rgb >> 16), byte(rgb >> 8), byte(rgb), 255}
	}
	im := image.NewRGBA(image.Rect(0, 0, 840, 800))
	for y := 0; y < 800; y++ {
		for x := 0; x < 840; x++ {
			u, v := float64(x-400), float64(y-400)
			a := int(250 + (.75*u+.26*v)/(1+.00018*u))
			b := int(250 + (.75*v-.26*u)/(1+.00018*u))
			for n := 0; n < id%4; n++ {
				a, b = 499-b, a
			}
			value := color.RGBA{156, 155, 159, 255}
			if a >= 0 && b >= 0 && a < 500 && b < 500 {
				value = colors[p.art.col[b*500+a]]
			}
			im.SetRGBA(x, y, value)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), o
}

func TestCardPhotos(t *testing.T) {
	for id := 0; id <= 6; id++ {
		input, o := cardFixture(t, id)
		settings, _ := json.Marshal(o)
		r, err := Calibrate(input, settings)
		if err != nil || r.Measurement.Card != id || len(r.Checks) != 36 || !r.Usable {
			t.Fatalf("卡 %d 识别为 %d，可用 %v，误差 %.2f → %.2f，%v", id, r.Measurement.Card, r.Usable, r.Before, r.After, err)
		}
		t.Log(id, r.Before, r.After)
		if id < 5 {
			for j, k := range r.Profile.K {
				if math.Abs(k-o.Profiles[id].K[j]) > .5 || math.Abs(r.Profile.E[j]-o.Profiles[id].E[j]) > .025 {
					t.Fatal(id, r.Profile)
				}
			}
		} else {
			if r.After >= r.Before || len(r.Compensation.Points) != 30 {
				t.Fatal("留出验证失败")
			}
			o.Compensation = r.Compensation
			if err := o.check(); err != nil {
				t.Fatal(err)
			}
			_, steps, seq, _ := cardLayout(id)
			if o.reflectance(steps, seq[0]) != r.Checks[0].Corrected || r.Checks[0].Corrected == r.Checks[0].Expected {
				t.Fatal("求解器未使用补偿")
			}
			o.Profiles[2].K[0]++
			if o.check() == nil {
				t.Fatal("档案变化后不应继续补偿")
			}
			o.Profiles[2].K[0]--
		}
		manual, _ := json.Marshal(calibrationInput{Centers: r.Centers, Profiles: o.Profiles})
		if m, e := Calibrate(input, manual); e != nil || m.After != r.After {
			t.Fatal("手动定位", id, e)
		}
		if dir := os.Getenv("CHROMARELIEF_FIXTURES"); dir != "" {
			file := filepath.Join(dir, string(rune('0'+id)))
			data, _ := json.Marshal(r)
			if err = os.WriteFile(file+".json", data, 0644); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(file+".png", input, 0644); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(file+"-settings.json", settings, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestCalibratedPreviewExport(t *testing.T) {
	data, o := cardFixture(t, 6)
	settings := func() []byte {
		raw, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	r, err := Calibrate(data, settings())
	if err != nil || !r.Usable {
		t.Fatal("补偿生成失败", err)
	}
	// 验证列已与预测完全一致时，即使训练色块仍有误差也不能应用补偿。
	for i, patch := range r.Checks {
		if patch.Validation {
			r.Measurement.Samples[i] = rgbLinear(patch.Expected)
		}
	}
	if v, err := analyzeMeasurement(r.Measurement, o.Profiles); err != nil || v.Usable {
		t.Fatal("验证列未改善", err)
	}
	var source, out bytes.Buffer
	if err := png.Encode(&source, flatSwatch(120, 120, color.NRGBA{35, 76, 148, 255})); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	old, err := Preview(ctx, source.Bytes(), settings())
	if err != nil {
		t.Fatal(err)
	}
	o.Compensation = r.Compensation
	current, err := Preview(ctx, source.Bytes(), settings())
	if err != nil || current.Key == old.Key {
		t.Fatal("补偿未改变预览", err)
	}
	o.PreviewKey = old.Key
	if err = WritePlate(ctx, &out, source.Bytes(), settings()); err == nil || out.Len() != 0 {
		t.Fatal("误用了旧预览")
	}
	o.PreviewKey = current.Key
	if err = WritePlate(ctx, &out, source.Bytes(), settings()); err != nil || out.Len() == 0 {
		t.Fatal("补偿后导出失败", err)
	}
}

func TestCalibrationRefusesInvalidData(t *testing.T) {
	if _, err := Calibrate(nil, []byte("{}")); err == nil {
		t.Fatal("接受了空照片")
	}
	p := cardPhoto{500, 500, make([]uint32, 500*500)}
	if _, _, err := p.locate(nil); err == nil {
		t.Fatal("接受了无编码的照片")
	}
	if _, err := analyzeMeasurement(Measurement{calibrationVersion, 1, make([]Vec, 36)}, testStyle().Profiles); err == nil {
		t.Fatal("接受了错误基底")
	}
	if _, err := calibrationPlan(7); err == nil {
		t.Fatal("接受了未知卡号")
	}
}
