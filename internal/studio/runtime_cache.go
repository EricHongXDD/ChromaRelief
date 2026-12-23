package studio

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

//go:embed models/*.onnx runtime/*
var modelFiles embed.FS

func runtimeName() string {
	osName := runtime.GOOS
	if osName == "darwin" {
		osName = "macos"
	}
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	return "runtime/" + osName + "-" + arch + ".bin"
}

func HasRuntime() bool {
	_, e := fs.Stat(modelFiles, runtimeName())
	return e == nil
}

// RuntimeNotices 返回与本次构建运行库相配套的许可证。
func RuntimeNotices() string {
	a, _ := modelFiles.ReadFile("runtime/ort-LICENSE")
	b, _ := modelFiles.ReadFile("runtime/ort-ThirdPartyNotices.txt")
	return string(a) + "\n\n" + string(b)
}

func sameFile(path string, size int, digest [32]byte) bool {
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() != int64(size) {
		return false
	}
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, io.LimitReader(f, int64(size)+1)); e != nil {
		return false
	}
	return [32]byte(h.Sum(nil)) == digest
}

// 原生动态库必须通过绝对路径加载。按内容摘要分代缓存，升级时不覆盖正在运行的版本。
func runtimeFile() (string, error) {
	raw, e := modelFiles.ReadFile(runtimeName())
	if e != nil {
		return "", fmt.Errorf("未包含 %s 的离线识别组件", runtime.GOOS)
	}
	dir, e := os.UserCacheDir()
	if e != nil {
		return "", e
	}
	suffix := map[string]string{"windows": ".dll", "linux": ".so", "darwin": ".dylib"}[runtime.GOOS]
	return materialize(dir, raw, suffix)
}

func materialize(dir string, raw []byte, suffix string) (string, error) {
	digest := sha256.Sum256(raw)
	dir = filepath.Join(dir, "ChromaRelief", "runtime", fmt.Sprintf("%x", digest))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "onnxruntime"+suffix)
	if sameFile(path, len(raw), digest) {
		return path, nil
	}
	f, e := os.CreateTemp(dir, ".ort-*")
	if e != nil {
		return "", e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(raw)
	if e == nil {
		e = f.Chmod(0700)
	}
	if cerr := f.Close(); e == nil {
		e = cerr
	}
	if e != nil {
		return "", e
	}
	if e = os.Rename(f.Name(), path); e != nil && !sameFile(path, len(raw), digest) {
		return "", e
	}
	if !sameFile(path, len(raw), digest) {
		return "", fmt.Errorf("识别组件校验失败")
	}
	return path, nil
}
