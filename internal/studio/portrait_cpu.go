package studio

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// ONNX Runtime C 接口第 20 版的固定函数表，仅使用 CPU。模型与运行库按随包摘要校验，
// 不从图片、环境变量或耗材档案接收可执行路径。整个进程共享会话，单次推理的张量立即释放。
const (
	ortCreateEnv        = 3
	ortDisableTelemetry = 6
	ortSessionFromArray = 8
	ortRun              = 9
	ortCreateOptions    = 10
	ortOptimizations    = 23
	ortThreads          = 24
	ortTensor           = 49
	ortMemory           = 69
	ortReleaseEnv       = 92
	ortReleaseStatus    = 93
	ortReleaseMemory    = 94
	ortReleaseValue     = 96
	ortReleaseOptions   = 100
)

type portraitCPU struct {
	api []uintptr

	env, mem uintptr
	sessions map[*portraitModel]uintptr
}

var cpu = sync.OnceValues(openPortraitCPU)
var cpuLock sync.Mutex

func runModel(m *portraitModel, input []float32) ([][]float32, error) {
	cpuLock.Lock()
	defer cpuLock.Unlock()
	engine, err := cpu()
	if err != nil {
		return nil, err
	}
	return engine.eval(m, input)
}

func portraitAsset(name, digest string) ([]byte, error) {
	b, e := modelFiles.ReadFile("models/" + name)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != digest {
		return nil, fmt.Errorf("识别组件 %s 校验失败", name)
	}
	return b, nil
}

// 两个地址均指向运行库持有的静态函数表，不涉及 Go 堆内存。
func ortTable(address uintptr, n int) []uintptr {
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&address))
	return unsafe.Slice((*uintptr)(ptr), n)
}

func openPortraitCPU() (*portraitCPU, error) {
	path, e := runtimeFile()
	if e != nil {
		return nil, e
	}
	addr, closeLib, e := openRuntime(path)
	if e != nil {
		return nil, fmt.Errorf("无法加载人像识别组件（%w）", e)
	}
	ready := false
	defer func() {
		if !ready {
			closeLib()
		}
	}()
	base, _, _ := purego.SyscallN(addr)
	if base == 0 {
		return nil, errors.New("无法读取识别组件接口")
	}
	table, _, _ := purego.SyscallN(ortTable(base, 2)[0], 20)
	if table == 0 {
		return nil, errors.New("识别组件版本不兼容")
	}
	// 成功时运行库在整个进程中保持加载，直接读取其静态表。
	// 避免从外部地址整块复制函数表触发 Go 1.26.0 的 amd64 编译器错误。
	c := &portraitCPU{
		api:      ortTable(table, ortReleaseOptions+1),
		sessions: make(map[*portraitModel]uintptr),
	}
	id := &[]byte("ChromaRelief\x00")[0]
	if e = c.call(ortCreateEnv, 3, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&c.env))); e != nil {
		return nil, e
	}
	if e = c.call(ortDisableTelemetry, c.env); e == nil {
		e = c.call(ortMemory, 1, 0, uintptr(unsafe.Pointer(&c.mem)))
	}
	if e != nil {
		c.release(ortReleaseEnv, c.env)
		return nil, e
	}
	ready = true
	return c, nil
}

//go:uintptrescapes
func (c *portraitCPU) call(index int, args ...uintptr) error {
	status, _, _ := purego.SyscallN(c.api[index], args...)
	if status == 0 {
		return nil
	}
	c.release(ortReleaseStatus, status)
	return fmt.Errorf("本机人像推理失败（接口 %d）", index)
}
func (c *portraitCPU) release(index int, handle uintptr) {
	if handle != 0 {
		purego.SyscallN(c.api[index], handle)
	}
}
func (c *portraitCPU) session(m *portraitModel) (uintptr, error) {
	if h := c.sessions[m]; h != 0 {
		return h, nil
	}
	b, e := portraitAsset(m.path, m.digest)
	if e != nil {
		return 0, e
	}
	var opts, h uintptr
	if e = c.call(ortCreateOptions, uintptr(unsafe.Pointer(&opts))); e != nil {
		return 0, e
	}
	defer c.release(ortReleaseOptions, opts)
	if e = c.call(ortThreads, opts, uintptr(min(runtime.GOMAXPROCS(0), 4))); e != nil {
		return 0, e
	}
	if e = c.call(ortOptimizations, opts, 99); e != nil {
		return 0, e
	}
	if e = c.call(ortSessionFromArray, c.env, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), opts, uintptr(unsafe.Pointer(&h))); e != nil {
		return 0, e
	}
	c.sessions[m] = h
	return h, nil
}

func (c *portraitCPU) eval(m *portraitModel, input []float32) ([][]float32, error) {
	if len(input) != m.input.size() {
		return nil, errors.New("人像识别输入尺寸不匹配")
	}
	session, e := c.session(m)
	if e != nil {
		return nil, e
	}
	n := len(m.outputs)
	output := make([][]float32, n)
	names := make([]*byte, n+1)
	values := make([]uintptr, n+1)
	var pinned runtime.Pinner
	defer pinned.Unpin()
	defer func() {
		for _, v := range values {
			c.release(ortReleaseValue, v)
		}
	}()
	for i := range values {
		spec, data := m.input, input
		if i > 0 {
			spec = m.outputs[i-1]
			data = make([]float32, spec.size())
			output[i-1] = data
		}
		names[i] = &append([]byte(spec.name), 0)[0]
		pinned.Pin(names[i])
		pinned.Pin(&data[0])
		e = c.call(ortTensor, c.mem, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*4),
			uintptr(unsafe.Pointer(&spec.shape[0])), uintptr(len(spec.shape)), 1, uintptr(unsafe.Pointer(&values[i])))
		if e != nil {
			return nil, e
		}
	}
	e = c.call(ortRun, session, 0, uintptr(unsafe.Pointer(&names[0])), uintptr(unsafe.Pointer(&values[0])), 1,
		uintptr(unsafe.Pointer(&names[1])), uintptr(n), uintptr(unsafe.Pointer(&values[1])))
	if e != nil {
		return nil, e
	}
	return output, nil
}
