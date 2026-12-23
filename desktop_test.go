package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDesktopJobs(t *testing.T) {
	d := &Desktop{ctx: t.Context()}
	started := make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- d.run(1, func(ctx context.Context) error {
			close(started)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Second):
				return errors.New("旧任务未收到取消信号")
			}
		})
	}()
	<-started
	if err := d.run(2, func(ctx context.Context) error {
		d.Cancel(1)
		return ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(<-first, context.Canceled) {
		t.Fatal("新任务必须中止前一个预览")
	}
	d.Cancel(4)
	for _, id := range []int{1, 3, 4} {
		err := d.run(id, func(context.Context) error { t.Fatal("过期请求被执行"); return nil })
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("取消已排队任务 %d: %v", id, err)
		}
	}
}

func TestImageIdentity(t *testing.T) {
	d := &Desktop{ctx: t.Context()}
	attach := func(v uint8) SourceImage {
		var b bytes.Buffer
		img := image.NewGray(image.Rect(0, 0, 50, 50))
		img.Set(10, 10, color.Gray{Y: v})
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		data := base64.StdEncoding.EncodeToString(b.Bytes())
		r, err := d.AttachImage(filepath.Join("原图", "列车.png"), data)
		if err != nil || len(r.Key) != 64 || r.Name != "列车.png" || len(r.Data) != 0 {
			t.Fatalf("%v %v", r, err)
		}
		return r
	}
	a, b := attach(0), attach(1)
	if _, err := d.active(a.Key); err == nil {
		t.Fatal("错误地接受了上张图片的标识")
	}
	if _, err := d.AttachImage("无效.png", "AA=="); err == nil {
		t.Fatal("无效图片未被拦截")
	}
	if _, err := d.active(b.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := decode("AQID", 2); err == nil {
		t.Fatal("未校验解码后的长度")
	}
}

func TestWriteOutput(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "浮雕.3mf")
	if err := os.WriteFile(name, []byte("已有内容"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"写入失败", "中途取消", "保存成功"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			err := writeOutput(ctx, name, func(w io.Writer) error {
				if _, e := io.WriteString(w, "最新内容"); e != nil {
					return e
				}
				switch mode {
				case "写入失败":
					return io.ErrShortWrite
				case "中途取消":
					cancel()
				}
				return nil
			})
			want := "已有内容"
			if mode == "保存成功" {
				want = "最新内容"
			}
			data, readErr := os.ReadFile(name)
			files, listErr := os.ReadDir(dir)
			if (err == nil) != (mode == "保存成功") || readErr != nil || listErr != nil || len(files) != 1 || string(data) != want {
				t.Fatalf("保存 %v，结果 %q，目录 %v", err, data, files)
			}
		})
	}
}

func TestBundledNotices(t *testing.T) {
	body := (&Desktop{}).Notices()
	for _, mark := range []string{"GPL-3.0-only", "GNU GENERAL PUBLIC LICENSE", "licenses/Go.txt", "licenses/Selfie.txt", "licenses/DeepGHS.txt", "licenses/YuNet.txt", "licenses/Anime-Face-Segmentation.txt"} {
		if !strings.Contains(body, mark) {
			t.Errorf("缺少随包许可 %s", mark)
		}
	}
}
