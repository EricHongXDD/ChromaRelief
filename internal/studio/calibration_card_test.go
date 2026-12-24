package studio

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCalibrationProjects(t *testing.T) {
	for id, name := range []string{"18600", "18200", "18400", "18101", "18100", "Mix5", "Mix10"} {
		p, err := calibrationPlan(id)
		if err != nil {
			t.Fatal(id, err)
		}
		if p.short() != 100 || p.art.order != "CMYKW" {
			t.Fatal("尺寸或槽位不符")
		}
		_, _, seq, _ := cardLayout(id)
		if len(seq) != 36 {
			t.Fatal("校准块数量不符")
		}
		for i, s := range seq {
			k := p.art.col[(20+i/6*12)*5*p.W+(20+i%6*12)*5]
			if p.art.inks[k].colors != s {
				t.Fatal(i, s)
			}
		}
		var buf bytes.Buffer
		if err = WriteCalibration(t.Context(), &buf, id); err != nil {
			t.Fatal(id, err)
		}
		if dir := os.Getenv("CHROMARELIEF_CARDS"); dir != "" {
			if err = os.WriteFile(filepath.Join(dir, "P3C-"+name+".3mf"), buf.Bytes(), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
