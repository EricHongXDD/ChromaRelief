package studio

import (
	"math"
	"os"
	"testing"
)

func TestPortraitRuntime(t *testing.T) {
	if !HasRuntime() && os.Getenv("CHROMARELIEF_REQUIRE_ORT") != "1" {
		t.Skip("未准备本机运行库")
	}
	for _, m := range []*portraitModel{illustrationDetector, photoDetector, illustrationParser, photoParser} {
		t.Run(m.path, func(t *testing.T) {
			input := make([]float32, m.input.size())
			results, e := inferPortrait(m, input)
			if e != nil {
				t.Fatal(e)
			}
			if len(results) != len(m.outputs) {
				t.Fatal("输出数量错误")
			}
			for j, a := range results {
				if len(a) != m.outputs[j].size() {
					t.Fatal("输出尺寸错误")
				}
				var hi float64
				for _, v := range a {
					hi = max(hi, math.Abs(float64(v)))
				}
				if !(hi > 0) || math.IsInf(hi, 0) {
					t.Fatal("未得到有效输出", j, hi)
				}
			}
		})
	}
}
