package studio

import (
	"encoding/binary"
	"image"
	"testing"
)

// 以非方形灰度网格覆盖镜像、旋转和对角转置，避免手机照片的选区与实际模型错位。
func TestPortraitOrientation(t *testing.T) {
	src := image.NewGray(image.Rect(2, 3, 5, 5))
	copy(src.Pix, "abcdef")
	for i, want := range []string{"abcdef", "cbafed", "fedcba", "defabc", "adbecf", "daebfc", "fcebda", "cfbead"} {
		v := i + 1
		for _, order := range []interface {
			binary.ByteOrder
			binary.AppendByteOrder
		}{binary.LittleEndian, binary.BigEndian} {
			data := []byte{255, 216, 255, 224, 0, 3, 7, 255, 255, 225, 0, 30, 'E', 'x', 'i', 'f', 0, 0}
			if order == binary.LittleEndian {
				data = append(data, 'I', 'I')
			} else {
				data = append(data, 'M', 'M')
			}
			data = order.AppendUint16(data, 42)
			data = order.AppendUint32(data, 8)
			data = order.AppendUint16(data, 1)
			data = order.AppendUint16(data, 0x112)
			data = order.AppendUint16(data, 3)
			data = order.AppendUint32(data, 1)
			data = order.AppendUint16(data, uint16(v))
			data = order.AppendUint16(data, 0)
			if jpegOrientation(data) != v {
				t.Fatal(v)
			}
			for k := 0; k < len(data); k++ {
				if jpegOrientation(data[:k]) != 1 {
					t.Fatal("不完整的方向标签被接受")
				}
			}
			order.PutUint32(data[22:], 0xffffffff)
			if jpegOrientation(data) != 1 {
				t.Fatal("接受了越界偏移量")
			}
		}
		view := uprightPhoto{src, v}
		r := view.Bounds()
		if (r.Dx() > r.Dy()) != (v < 5) {
			t.Fatal("宽高顺序错误")
		}
		got := samplePicture(view, r.Dx(), r.Dy())
		for j, u := range got {
			if byte(u) != want[j] {
				t.Fatalf("方向 %d 的第 %d 个像素错误", v, j)
			}
		}
	}
}
