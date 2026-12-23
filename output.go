package main

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

func (d *Desktop) chooseDestination(title, name, ext string) (string, error) {
	name = strings.Map(func(c rune) rune {
		if c < 32 || strings.ContainsRune("<>:\"/\\|?*", c) {
			return '_'
		}
		return c
	}, filepath.Base(name))
	if !strings.HasSuffix(strings.ToLower(name), ext) {
		name += ext
	}
	path, err := wr.SaveFileDialog(d.ctx, wr.SaveDialogOptions{
		Title: title, DefaultFilename: name,
		Filters:              []wr.FileFilter{{DisplayName: strings.ToUpper(ext[1:]), Pattern: "*" + ext}},
		CanCreateDirectories: true,
	})
	if path == "" || err != nil {
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(path), ext) {
		path += ext
		// 对话框只会确认原始文件名，补上扩展名时要防止误覆盖。
		if _, err = os.Lstat(path); !os.IsNotExist(err) {
			return "", errors.New("同名文件已存在，请选择完整文件名确认替换")
		}
	}
	return path, nil
}

// 在目标目录内生成临时文件。完成写入和关闭检查后才替换用户选择的文件。
func writeOutput(ctx context.Context, path string, write func(io.Writer) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".chromarelief-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = write(f)
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}

func (d *Desktop) Save(title, name, kind, content string) (string, error) {
	var payload []byte
	switch kind {
	case "png":
		b, e := decode(content, 96<<20)
		if e != nil {
			return "", e
		}
		if _, e = png.DecodeConfig(bytes.NewReader(b)); e != nil {
			return "", errors.New("预览图无效")
		}
		payload = b
	case "csv":
		if len(content) > 1<<20 {
			return "", errors.New("报表太大")
		}
		payload = []byte("\ufeff" + content)
	default:
		return "", errors.New("不支持的文件类型")
	}
	path, e := d.chooseDestination(title, name, "."+kind)
	if path == "" || e != nil {
		return "", e
	}
	if e = writeOutput(d.ctx, path, func(w io.Writer) error { _, e := w.Write(payload); return e }); e != nil {
		return "", e
	}
	return filepath.Base(path), nil
}
