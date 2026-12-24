package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/EricHongXDD/ChromaRelief/internal/studio"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Desktop 只持有当前图像与计算任务。跨视图调用只传图像指纹和参数。
type Desktop struct {
	ctx     context.Context
	mu      sync.Mutex
	serial  sync.Mutex
	latest  int
	cancel  context.CancelFunc
	imageID string
	image   []byte
}

type Startup struct {
	Platform string
	Version  string
	Stock    json.RawMessage
	Palette  studio.Presets
	Portrait bool
}

func (d *Desktop) Init() Startup {
	return Startup{runtime.GOOS, version, studio.Stock(), studio.Defaults(), studio.HasRuntime()}
}

func (d *Desktop) Notices() string {
	var out strings.Builder
	fmt.Fprintln(&out, "ChromaRelief · Copyright © 2026 EricHongXDD · GPL-3.0-only")
	fs.WalkDir(licenseFS, ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			b, _ := licenseFS.ReadFile(path)
			fmt.Fprintf(&out, "\n%s\n\n%s\n", path, b)
		}
		return nil
	})
	out.WriteString(studio.RuntimeNotices())
	return out.String()
}

func (d *Desktop) stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cancel != nil {
		d.cancel()
	}
}
func (d *Desktop) Cancel(id int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if id >= d.latest {
		d.latest = id
		if d.cancel != nil {
			d.cancel()
		}
	}
}

// 预览可被后一次设置变更抢占。执行中的导出由同一队列保护。
func (d *Desktop) run(id int, work func(context.Context) error) error {
	d.mu.Lock()
	if id <= d.latest {
		d.mu.Unlock()
		return context.Canceled
	}
	if d.cancel != nil {
		d.cancel()
	}
	ctx, cancel := context.WithCancel(d.ctx)
	d.latest, d.cancel = id, cancel
	d.mu.Unlock()
	defer cancel()
	d.serial.Lock()
	defer d.serial.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return work(ctx)
}

func (d *Desktop) Solve(id int, settings string) (result studio.Result, err error) {
	err = d.run(id, func(ctx context.Context) error {
		var e error
		result, e = studio.SolveStock(ctx, []byte(settings))
		return e
	})
	return
}
func (d *Desktop) active(key string) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if key == "" || key != d.imageID {
		return nil, errors.New("图片已变更，请重新预览")
	}
	return d.image, nil
}
func (d *Desktop) Preview(id int, key, settings string) (result studio.PlatePreview, err error) {
	data, e := d.active(key)
	if e != nil {
		return result, e
	}
	err = d.run(id, func(ctx context.Context) error {
		var e error
		result, e = studio.Preview(ctx, data, []byte(settings))
		return e
	})
	return
}

type SourceImage struct {
	Name, Kind, Key string
	Data            []byte `json:",omitempty"`
}

func (d *Desktop) attach(name string, b []byte, include bool) (SourceImage, error) {
	kind, e := studio.CheckImage(b)
	if e != nil {
		return SourceImage{}, e
	}
	item := SourceImage{Name: filepath.Base(name), Kind: kind, Key: fmt.Sprintf("%x", sha256.Sum256(b))}
	if include {
		item.Data = b
	}
	d.mu.Lock()
	d.imageID, d.image = item.Key, b
	d.mu.Unlock()
	return item, nil
}

func (d *Desktop) AttachImage(name, data string) (SourceImage, error) {
	b, e := decode(data, 96<<20)
	if e != nil {
		return SourceImage{}, e
	}
	return d.attach(name, b, false)
}

// 仅接收原生对话框选定的路径，不提供任意文件系统读取接口。
func (d *Desktop) OpenImage(title string) (SourceImage, error) {
	path, err := wr.OpenFileDialog(d.ctx, wr.OpenDialogOptions{Title: title, Filters: []wr.FileFilter{{DisplayName: "PNG / JPEG / WebP / BMP / AVIF", Pattern: "*.png;*.jpg;*.jpeg;*.webp;*.bmp;*.avif"}}})
	if err != nil || path == "" {
		return SourceImage{}, err
	}
	b, err := readLimited(path, 96<<20)
	if err != nil {
		return SourceImage{}, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".webp" || ext == ".bmp" || ext == ".avif" {
		return SourceImage{Name: filepath.Base(path), Kind: ext[1:], Data: b}, nil
	}
	return d.attach(path, b, true)
}

type ProfileImport struct {
	Name string
	studio.Imports
	Error string
}

func (d *Desktop) OpenProfiles(title string) ([]ProfileImport, error) {
	paths, err := wr.OpenMultipleFilesDialog(d.ctx, wr.OpenDialogOptions{Title: title, Filters: []wr.FileFilter{{DisplayName: "Lumina · ZIP / JSON", Pattern: "*.zip;*.json"}}})
	if err != nil {
		return nil, err
	}
	var results []ProfileImport
	for _, p := range paths {
		r := ProfileImport{Name: filepath.Base(p)}
		b, e := readLimited(p, 128<<20)
		if e == nil {
			r.Imports, e = studio.ReadProfile(r.Name, b)
		}
		if e != nil {
			r.Error = e.Error()
		}
		results = append(results, r)
	}
	return results, nil
}
func (d *Desktop) ReadProfile(name, data string) (studio.Imports, error) {
	b, e := decode(data, 128<<20)
	if e != nil {
		return studio.Imports{}, e
	}
	return studio.ReadProfile(filepath.Base(name), b)
}

func (d *Desktop) Calibrate(data, settings string) (studio.CalibrationResult, error) {
	b, err := decode(data, 18<<20)
	if err != nil {
		return studio.CalibrationResult{}, err
	}
	return studio.Calibrate(b, []byte(settings))
}

func (d *Desktop) SaveCard(card int, name string) (string, error) {
	path, err := d.chooseDestination(name, name, ".3mf")
	if err != nil || path == "" {
		return "", err
	}
	err = writeOutput(d.ctx, path, func(w io.Writer) error { return studio.WriteCalibration(d.ctx, w, card) })
	return filepath.Base(path), err
}

func (d *Desktop) SaveCalibration(data string) (string, error) {
	if len(data) > 1<<20 || !json.Valid([]byte(data)) {
		return "", errors.New("无效的校准档案")
	}
	path, err := d.chooseDestination("ChromaRelief", "P3C-CMYKW.json", ".json")
	if err != nil || path == "" {
		return "", err
	}
	err = writeOutput(d.ctx, path, func(w io.Writer) error { _, e := io.WriteString(w, data); return e })
	return filepath.Base(path), err
}

func readLimited(path string, maxSize int64) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return nil, fmt.Errorf("请选择 %d MB 以内的常规文件", maxSize>>20)
	}
	b, e := io.ReadAll(io.LimitReader(f, maxSize+1))
	if int64(len(b)) > maxSize {
		return nil, errors.New("文件太大")
	}
	return b, e
}

func decode(s string, limit int) ([]byte, error) {
	if len(s) > base64.StdEncoding.EncodedLen(limit) {
		return nil, errors.New("文件太大")
	}
	b, e := base64.StdEncoding.DecodeString(s)
	if e != nil || len(b) > limit {
		return nil, errors.New("无法读取文件")
	}
	return b, nil
}

func (d *Desktop) Export(id int, title, name, key, settings string) (result string, err error) {
	var data []byte
	if key != "" {
		data, err = d.active(key)
		if err != nil {
			return
		}
	}
	err = d.run(id, func(ctx context.Context) error {
		path, e := d.chooseDestination(title, name, ".3mf")
		if path == "" || e != nil {
			return e
		}
		e = writeOutput(ctx, path, func(w io.Writer) error {
			if data != nil {
				return studio.WritePlate(ctx, w, data, []byte(settings))
			}
			return studio.WriteStock(ctx, w, []byte(settings))
		})
		if e == nil {
			result = filepath.Base(path)
		}
		return e
	})
	return
}
