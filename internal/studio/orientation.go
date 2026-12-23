package studio

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

// 系统视图会按拍摄方向显示手机照片。解码 JPEG 时在同一方向取样，保持头像、识别范围和导出位置对齐。
// 只读取首个 IFD 的方向标签。无效偏移、截断段和不支持的值均按未旋转处理。
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}
	for p := 2; p < len(data) && data[p] == 0xff; {
		for p < len(data) && data[p] == 0xff {
			p++
		}
		if p+3 > len(data) {
			break
		}
		tag := data[p]
		p++
		if tag == 0xda || tag == 0xd9 {
			break
		}
		if tag == 1 || tag >= 0xd0 && tag <= 0xd8 {
			continue
		}
		size := int(binary.BigEndian.Uint16(data[p:]))
		if size < 2 || size > len(data)-p {
			break
		}
		block := data[p+2 : p+size]
		p += size
		if tag != 0xe1 || !bytes.HasPrefix(block, []byte("Exif\x00\x00")) || len(block) < 14 {
			continue
		}
		t := block[6:]
		var order binary.ByteOrder
		switch string(t[:4]) {
		case "II*\x00":
			order = binary.LittleEndian
		case "MM\x00*":
			order = binary.BigEndian
		default:
			continue
		}
		first := int(order.Uint32(t[4:]))
		if first < 8 || first > len(t)-2 {
			continue
		}
		n := int(order.Uint16(t[first:]))
		entries := t[first+2:]
		for ; n > 0 && len(entries) >= 12; n-- {
			if order.Uint16(entries) == 0x112 && order.Uint16(entries[2:]) == 3 && order.Uint32(entries[4:]) == 1 {
				if v := order.Uint16(entries[8:]); v >= 1 && v <= 8 {
					return int(v)
				}
			}
			entries = entries[12:]
		}
	}
	return 1
}

type uprightPhoto struct {
	image.Image
	dir int
}

func (p uprightPhoto) Bounds() image.Rectangle {
	r := p.Image.Bounds()
	if p.dir >= 5 {
		return image.Rect(0, 0, r.Dy(), r.Dx())
	}
	return image.Rect(0, 0, r.Dx(), r.Dy())
}

func (p uprightPhoto) At(x, y int) color.Color {
	r := p.Image.Bounds()
	if p.dir >= 5 {
		x, y = y, x
	}
	if p.dir == 2 || p.dir == 3 || p.dir == 7 || p.dir == 8 {
		x = r.Dx() - 1 - x
	}
	if p.dir == 3 || p.dir == 4 || p.dir == 6 || p.dir == 7 {
		y = r.Dy() - 1 - y
	}
	return p.Image.At(r.Min.X+x, r.Min.Y+y)
}
