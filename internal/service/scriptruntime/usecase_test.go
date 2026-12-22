package scriptruntime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

func newTestUsecase(t *testing.T) *Usecase {
	t.Helper()
	lg := logger.DefaultLogger().Build()
	uc := NewUsecase(&lg)
	t.Cleanup(func() {
		_ = uc.Close(context.Background())
	})
	return uc
}

func sampleRequest() restrequest.RequestResponse {
	return restrequest.RequestResponse{
		ID:     "req-1",
		Name:   "Get Users",
		Method: "GET",
		URL: collection.RequestURL{
			Raw:      "https://api.example.com/v1/users?active=true",
			Protocol: "https",
			Host:     []string{"api", "example", "com"},
			Path:     []string{"v1", "users"},
			Query: []collection.Property{
				{Id: "q-1", Key: "active", Value: "true"},
			},
		},
		Headers: []collection.Header{
			{Id: "h-1", Key: "Accept", Value: "application/json"},
		},
		Query: []collection.Property{
			{Id: "q-1", Key: "active", Value: "true"},
		},
		Body: &collection.RequestBody{Mode: "raw", Raw: ""},
		Auth: &collection.ReqAuth{Type: "noauth", AuthSource: "none"},
	}
}

func TestScriptHostWasmFreshness(t *testing.T) {
	wantRaw, err := os.ReadFile("scripthost.sha256")
	if err != nil {
		t.Fatalf("read scripthost.sha256: %v", err)
	}
	want := strings.TrimSpace(string(wantRaw))

	h := sha256.New()
	for _, name := range []string{"index.js", "index.d.ts"} {
		data, err := os.ReadFile(filepath.Join("scripthost", name))
		if err != nil {
			t.Fatalf("read scripthost/%s: %v", name, err)
		}
		normalized := strings.ReplaceAll(string(data), "\r\n", "\n")
		h.Write([]byte(name + "\n"))
		h.Write([]byte(normalized))
		h.Write([]byte("\n"))
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != want {
		t.Fatalf("scripthost.wasm is stale (got sha256 %s, want %s); run `node build.mjs` in scripthost/", got, want)
	}
}

func TestUsecase_EmptyScriptFastPath(t *testing.T) {
	uc := newTestUsecase(t)
	req := sampleRequest()

	preOut, err := uc.RunPreRequest(context.Background(), PreRequestInput{
		Script:    "   \n\t  ",
		Request:   req,
		Variables: map[string]string{"k": "v"},
	})
	if err != nil {
		t.Fatalf("RunPreRequest empty err = %v", err)
	}
	if !preOut.OK || preOut.Request.ID != req.ID || len(preOut.Mutations) != 0 || len(preOut.Logs) != 0 {
		t.Fatalf("unexpected empty preOut: %+v", preOut)
	}

	postOut, err := uc.RunPostRequest(context.Background(), PostRequestInput{
		Script: "",
		Response: ScriptResponseInput{
			StatusCode: 200,
			StatusText: "OK",
		},
	})
	if err != nil {
		t.Fatalf("RunPostRequest empty err = %v", err)
	}
	if !postOut.OK || len(postOut.Mutations) != 0 || len(postOut.Logs) != 0 {
		t.Fatalf("unexpected empty postOut: %+v", postOut)
	}
}

func TestUsecase_WalltimeAndCSPRNG(t *testing.T) {
	uc := newTestUsecase(t)
	if err := uc.Warmup(context.Background()); err != nil {
		t.Fatalf("Warmup failed: %v", err)
	}

	script := `
		const now = Date.now();
		const r1 = Math.random();
		const c1 = CryptoJS.lib.WordArray.random(16).toString();
		return { now, r1, c1 };
	`
	out1, err := uc.RunPreRequest(context.Background(), PreRequestInput{Script: script, Request: sampleRequest()})
	if err != nil || !out1.OK {
		t.Fatalf("run 1 failed: err=%v out=%+v", err, out1)
	}
	out2, err := uc.RunPreRequest(context.Background(), PreRequestInput{Script: script, Request: sampleRequest()})
	if err != nil || !out2.OK {
		t.Fatalf("run 2 failed: err=%v out=%+v", err, out2)
	}

	var res1, res2 struct {
		Now int64   `json:"now"`
		R1  float64 `json:"r1"`
		C1  string  `json:"c1"`
	}
	if err := json.Unmarshal(out1.Result, &res1); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out2.Result, &res2); err != nil {
		t.Fatal(err)
	}

	if res1.Now < 1700000000000 {
		t.Fatalf("Date.now() did not use real walltime: %d", res1.Now)
	}
	if res1.R1 == res2.R1 || res1.C1 == res2.C1 {
		t.Fatalf("expected distinct random outputs across runs, got r=(%v,%v) c=(%q,%q)", res1.R1, res2.R1, res1.C1, res2.C1)
	}
}

func TestUsecase_TimeoutMemoryIsolationAndHygiene(t *testing.T) {
	lg := logger.DefaultLogger().Build()
	uc := newUsecaseWithConfig(&lg, 5*time.Second, defaultMaxMemoryPages)
	t.Cleanup(func() {
		_ = uc.Close(context.Background())
	})

	if err := uc.Warmup(context.Background()); err != nil {
		t.Fatalf("Warmup failed: %v", err)
	}

	// 1. 5s infinite-loop timeout returns script outcome (err == nil)
	t0 := time.Now()
	timeoutOut, err := uc.RunPreRequest(context.Background(), PreRequestInput{
		Script:  `while (true) {}`,
		Request: sampleRequest(),
	})
	elapsed := time.Since(t0)
	if err != nil {
		t.Fatalf("expected nil host error on script timeout, got %v", err)
	}
	if timeoutOut.OK || timeoutOut.Error != "Pre-request script timed out (5s)" {
		t.Fatalf("unexpected timeoutOut: %+v", timeoutOut)
	}
	if elapsed < 4800*time.Millisecond || elapsed > 6500*time.Millisecond {
		t.Fatalf("expected ~5s timeout, got %v", elapsed)
	}

	// 2. Caller cancellation surfaces as host error quickly
	cancelCtx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	tCancel := time.Now()
	_, cancelErr := uc.RunPostRequest(cancelCtx, PostRequestInput{
		Script:   `while (true) {}`,
		Response: ScriptResponseInput{StatusCode: 200, StatusText: "OK"},
	})
	if cancelErr == nil || time.Since(tCancel) > time.Second {
		t.Fatalf("expected fast host cancellation error, got err=%v elapsed=%v", cancelErr, time.Since(tCancel))
	}

	// 3. 64 MB memory bomb traps cleanly without crashing host
	oomOut, err := uc.RunPostRequest(context.Background(), PostRequestInput{
		Script:   `const a = []; for (;;) { a.push(new Array(1e6)); }`,
		Response: ScriptResponseInput{StatusCode: 200, StatusText: "OK"},
	})
	if err != nil {
		t.Fatalf("expected nil host error on guest OOM, got %v", err)
	}
	if oomOut.OK || !strings.Contains(strings.ToLower(oomOut.Error), "memory") {
		t.Fatalf("expected out-of-memory error outcome, got %+v", oomOut)
	}

	// 4. Isolation: fetch, fs, process, Http.request blocked
	isoOut, err := uc.RunPostRequest(context.Background(), PostRequestInput{
		Script: `
			let fsErr = '';
			try { require('fs'); } catch (e) { fsErr = e.message; }
			let fetchErr = '';
			try { fetch('https://example.com'); } catch (e) { fetchErr = e.message; }
			return {
				hasProcess: typeof process !== 'undefined',
				hasDeno: typeof Deno !== 'undefined',
				fsErr,
				fetchErr
			};
		`,
		Response: ScriptResponseInput{StatusCode: 200, StatusText: "OK"},
	})
	if err != nil || !isoOut.OK {
		t.Fatalf("isolation script failed: err=%v out=%+v", err, isoOut)
	}
	var iso struct {
		HasProcess bool   `json:"hasProcess"`
		HasDeno    bool   `json:"hasDeno"`
		FsErr      string `json:"fsErr"`
		FetchErr   string `json:"fetchErr"`
	}
	if err := json.Unmarshal(isoOut.Result, &iso); err != nil {
		t.Fatal(err)
	}
	if iso.HasProcess || iso.HasDeno || iso.FsErr == "" || iso.FetchErr == "" {
		t.Fatalf("isolation check failed: %+v", iso)
	}

	httpTrapOut, err := uc.RunPostRequest(context.Background(), PostRequestInput{
		Script:   `Http.request({ url: 'https://example.com' });`,
		Response: ScriptResponseInput{StatusCode: 200, StatusText: "OK"},
	})
	if err != nil || httpTrapOut.OK || !strings.Contains(httpTrapOut.Error, "not allowed") {
		t.Fatalf("expected host Http.request denial, got err=%v out=%+v", err, httpTrapOut)
	}

	// 5. Partial logs/tests survive runtime throw
	errOut, err := uc.RunPostRequest(context.Background(), PostRequestInput{
		Script: `
			console.log("before crash");
			pm.test("passes first", () => pm.expect(1).to.equal(1));
			throw new Error("boom");
		`,
		Response: ScriptResponseInput{StatusCode: 200, StatusText: "OK"},
	})
	if err != nil || errOut.OK || errOut.Error != "boom" {
		t.Fatalf("expected uncaught throw outcome, got err=%v out=%+v", err, errOut)
	}
	if len(errOut.Logs) != 2 || len(errOut.Tests) != 1 || !errOut.Tests[0].Passed {
		t.Fatalf("expected partial logs/tests preserved, got logs=%+v tests=%+v", errOut.Logs, errOut.Tests)
	}

	// 6. Post-trap pool hygiene
	cleanOut, err := uc.RunPreRequest(context.Background(), PreRequestInput{
		Script:  `pm.variables.set("recovered", "yes"); return 99;`,
		Request: sampleRequest(),
	})
	if err != nil || !cleanOut.OK || string(cleanOut.Result) != "99" {
		t.Fatalf("post-trap run failed: err=%v out=%+v", err, cleanOut)
	}
}
