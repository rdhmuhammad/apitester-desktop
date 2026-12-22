package scriptruntime

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	extism "github.com/extism/go-sdk"
	"github.com/tetratelabs/wazero"
)

//go:embed scripthost.wasm
var scripthostWasm []byte

const (
	defaultScriptTimeout  = 5 * time.Second
	defaultMaxMemoryPages = 1024 // 1024 * 64 KiB = 64 MiB
)

type wasmEngine struct {
	timeout  time.Duration
	maxPages uint32

	compileOnce sync.Once
	compiled    *extism.CompiledPlugin
	compileErr  error
}

func newWasmEngine(timeout time.Duration, maxPages uint32) *wasmEngine {
	if timeout <= 0 {
		timeout = defaultScriptTimeout
	}
	if maxPages == 0 {
		maxPages = defaultMaxMemoryPages
	}
	return &wasmEngine{
		timeout:  timeout,
		maxPages: maxPages,
	}
}

func (e *wasmEngine) compile(ctx context.Context) (*extism.CompiledPlugin, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e.compileOnce.Do(func() {
		manifest := extism.Manifest{
			Wasm: []extism.Wasm{
				extism.WasmData{Data: scripthostWasm, Name: "scripthost"},
			},
			Memory: &extism.ManifestMemory{
				MaxPages: e.maxPages,
			},
		}
		cfg := extism.PluginConfig{
			RuntimeConfig: wazero.NewRuntimeConfig().WithCloseOnContextDone(true),
			// extism-js imports wasi_snapshot_preview1; AllowedPaths/AllowedHosts stay nil so FS & network remain denied.
			EnableWasi: true,
		}
		e.compiled, e.compileErr = extism.NewCompiledPlugin(context.Background(), manifest, cfg, nil)
	})
	if e.compileErr != nil {
		return nil, e.compileErr
	}
	return e.compiled, nil
}

func (e *wasmEngine) close(ctx context.Context) error {
	if e.compiled == nil {
		return nil
	}
	return e.compiled.Close(ctx)
}

func (e *wasmEngine) execute(ctx context.Context, payload []byte, timeoutMsg string) (guestOutput, error) {
	compiled, err := e.compile(ctx)
	if err != nil {
		return guestOutput{}, err
	}

	// Provide real walltime, monotime, and CSPRNG so Date.now() and Math.random() match browser semantics.
	moduleCfg := wazero.NewModuleConfig().
		WithSysWalltime().
		WithSysNanotime().
		WithRandSource(rand.Reader)

	inst, err := compiled.Instance(ctx, extism.PluginInstanceConfig{ModuleConfig: moduleCfg})
	if err != nil {
		return guestOutput{}, err
	}
	defer inst.Close(context.Background())

	execCtx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()

	_, outBytes, callErr := inst.CallWithContext(execCtx, "run", payload)
	if callErr != nil {
		return handleCallError(ctx, execCtx, callErr, timeoutMsg)
	}

	var out guestOutput
	if err := json.Unmarshal(outBytes, &out); err != nil {
		return guestOutput{}, fmt.Errorf("unmarshal script output: %w", err)
	}
	return out, nil
}

func handleCallError(parentCtx context.Context, execCtx context.Context, callErr error, timeoutMsg string) (guestOutput, error) {
	if parentCtx.Err() != nil {
		return guestOutput{}, parentCtx.Err()
	}
	if errors.Is(execCtx.Err(), context.DeadlineExceeded) {
		return guestOutput{OK: false, Error: timeoutMsg}, nil
	}
	msg := strings.SplitN(callErr.Error(), "\nwasm stack trace:", 2)[0]
	return guestOutput{OK: false, Error: strings.TrimSpace(msg)}, nil
}
