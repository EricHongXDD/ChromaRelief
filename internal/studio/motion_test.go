package studio

import (
	"encoding/json"
	"testing"
)

func TestLayerSharing(t *testing.T) {
	g := paintGroup{window: band{0, 4}, colors: []Tone{{}, {}}, edges: [][]int{nil, {12}}}
	initial := Point{Code: 0x2222}
	close := Point{Code: 0x1112, Lab: Vec{0.7, 0, 0}}
	far := Point{Code: 0x1111, Lab: Vec{1.1, 0, 0}}
	selected := g.reduceEdges(1, []Point{{Code: 0x1111}}, []Point{initial, close, far}, []uint16{6, 6, 6, 6}, initial)
	if selected != close {
		t.Fatal("共边优化不得突破色簇误差上限", selected)
	}
}

func TestMotionSettings(t *testing.T) {
	p := testTile()
	for _, raised := range []bool{false, true} {
		if raised {
			p.Tops = []byte{10}
			p.Height = .08
		}
		c := map[string]json.RawMessage{}
		if err := json.Unmarshal(p.settings(), &c); err != nil {
			t.Fatal(err)
		}
		if !raised && c["travel_speed"] != nil {
			t.Fatal("平面工程不应改用浮雕参数")
		}
		if raised {
			for key, value := range map[string]string{
				"travel_speed": `["1400","1400","1400"]`, "default_acceleration": `["8000","8000","8000"]`,
				"outer_wall_speed": `["60","60","60"]`, "enable_prime_tower": `"1"`,
				"filament_max_volumetric_speed": `["12","12","12","12","12","12","12"]`,
			} {
				b, err := json.Marshal(c[key])
				if err != nil || string(b) != value {
					t.Fatalf("%s 设置不符 %s", key, b)
				}
			}
		}
	}
}
