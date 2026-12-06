package collie

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func stubMemGuardGlobals(t *testing.T) {
	t.Helper()
	origGOOS := memGuardGOOS
	origProc := memGuardProcRoot
	origEnv := memGuardGetenv
	origReadHost := memGuardReadHostMemory
	origReadRSS := memGuardReadTreeRSS
	origRunCmd := memGuardRunCmd
	origSelf := memGuardSelfPID
	t.Cleanup(func() {
		memGuardGOOS = origGOOS
		memGuardProcRoot = origProc
		memGuardGetenv = origEnv
		memGuardReadHostMemory = origReadHost
		memGuardReadTreeRSS = origReadRSS
		memGuardRunCmd = origRunCmd
		memGuardSelfPID = origSelf
	})
}

func TestReadHostMemoryCrossPlatform(t *testing.T) {
	t.Run("linux_meminfo_and_psi", func(t *testing.T) {
		stubMemGuardGlobals(t)
		proc := t.TempDir()
		memGuardGOOS = "linux"
		memGuardProcRoot = proc

		meminfo := strings.Join([]string{
			"MemTotal:       67108864 kB",
			"MemFree:         2097152 kB",
			"MemAvailable:   16777216 kB",
			"SwapTotal:       8388608 kB",
			"SwapFree:        4194304 kB",
		}, "\n") + "\n"
		if err := os.WriteFile(filepath.Join(proc, "meminfo"), []byte(meminfo), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(proc, "pressure"), 0o755); err != nil {
			t.Fatal(err)
		}
		psi := "some avg10=12.50 avg60=3.10 avg300=1.00 total=999\nfull avg10=2.25 avg60=0.50 avg300=0.10 total=100\n"
		if err := os.WriteFile(filepath.Join(proc, "pressure", "memory"), []byte(psi), 0o600); err != nil {
			t.Fatal(err)
		}

		s, ok := readHostMemory()
		if !ok {
			t.Fatal("readHostMemory() = false on linux, want true")
		}
		if s.TotalBytes != 64*herdrGiB || s.AvailableBytes != 16*herdrGiB ||
			s.SwapTotalBytes != 8*herdrGiB || s.SwapFreeBytes != 4*herdrGiB ||
			s.PSISomeAvg10 != 12.50 || s.PSIFullAvg10 != 2.25 || s.OS != "linux" {
			t.Fatalf("unexpected linux sample: %+v", s)
		}

		// Missing PSI file must still succeed (PSI is optional).
		_ = os.Remove(filepath.Join(proc, "pressure", "memory"))
		s2, ok2 := readHostMemory()
		if !ok2 || s2.TotalBytes != 64*herdrGiB || s2.PSISomeAvg10 != 0 {
			t.Fatalf("linux without PSI failed: ok=%v sample=%+v", ok2, s2)
		}

		// Fallback without MemAvailable sums MemFree + Buffers + Cached.
		fallbackRaw := "MemTotal: 16777216 kB\nMemFree: 1048576 kB\nBuffers: 1048576 kB\nCached: 2097152 kB\n"
		sf, okf := parseLinuxMemInfo(fallbackRaw)
		if !okf || sf.TotalBytes != 16*herdrGiB || sf.AvailableBytes != 4*herdrGiB {
			t.Fatalf("fallback parseLinuxMemInfo = (%+v, %v)", sf, okf)
		}
	})

	t.Run("darwin_sysctl_and_vm_stat_zero_cgo", func(t *testing.T) {
		stubMemGuardGlobals(t)
		memGuardGOOS = "darwin"
		memGuardRunCmd = func(ctx context.Context, name string, args ...string) ([]byte, error) {
			switch name {
			case "sysctl":
				return []byte(strconv.FormatUint(32*herdrGiB, 10) + "\n"), nil
			case "vm_stat":
				// 16384-byte pages (Apple Silicon): free 131072 (2 GiB) + inactive 131072 (2 GiB) + spec 65536 (1 GiB) = 5 GiB
				return []byte(strings.Join([]string{
					"Mach Virtual Memory Statistics: (page size of 16384 bytes)",
					"Pages free:                              131072.",
					"Pages active:                            500000.",
					"Pages inactive:                          131072.",
					"Pages speculative:                        65536.",
					"Pages wired down:                        200000.",
				}, "\n")), nil
			default:
				return nil, errors.New("unexpected command")
			}
		}
		s, ok := readHostMemory()
		if !ok {
			t.Fatal("readHostMemory() = false on darwin, want true")
		}
		if s.TotalBytes != 32*herdrGiB || s.AvailableBytes != 5*herdrGiB || s.OS != "darwin" {
			t.Fatalf("unexpected darwin sample: %+v", s)
		}
	})
}

func TestMemGuardThresholdsHysteresisAndConfirmation(t *testing.T) {
	t.Parallel()
	// 1) Threshold calculation across <32 GiB, >=32 GiB, and COLLIE_MEM_WARN_PCT override.
	th16, ok := calcMemThresholds(16*herdrGiB, "")
	if !ok || th16.WarnEnter != pctBytes(16*herdrGiB, 15.0) || th16.CritEnter != 2*herdrGiB || th16.CritExit <= th16.CritEnter {
		t.Fatalf("16 GiB thresholds unexpected: %+v (ok=%v)", th16, ok)
	}
	// 12 GiB: 15% = 1.8 GiB < 2 GiB small-host floor -> WarnEnter = 2 GiB
	th12, _ := calcMemThresholds(12*herdrGiB, "")
	if th12.WarnEnter != 2*herdrGiB || th12.CritEnter != 2*herdrGiB {
		t.Fatalf("12 GiB small-host floor mismatch: %+v", th12)
	}
	// 20 GiB: >=20 GiB -> CritExit == exact 12%
	th256, _ := calcMemThresholds(256*herdrGiB, "")
	if th256.WarnEnter != pctBytes(256*herdrGiB, 15.0) ||
		th256.CritEnter != pctBytes(256*herdrGiB, 8.0) ||
		th256.CritExit != pctBytes(256*herdrGiB, 12.0) {
		t.Fatalf("256 GiB thresholds unexpected: %+v", th256)
	}
	// 32 GiB >= 32 GiB floor (4 GiB vs 15%=4.8 GiB); 24 GiB override to 25%
	thOverride, _ := calcMemThresholds(100*herdrGiB, "25%")
	if thOverride.WarnEnter != 25*herdrGiB {
		t.Fatalf("COLLIE_MEM_WARN_PCT=25%% got WarnEnter=%s, want 25 GiB", formatBytesIEC(thOverride.WarnEnter))
	}

	// 2) State machine: 2-sample confirmation, spike rejection, Warning->Critical, and hysteresis.
	now := time.Now()
	total := 100 * herdrGiB
	sample := func(availGiB uint64) HostMemorySample {
		return HostMemorySample{TotalBytes: total, AvailableBytes: availGiB * herdrGiB}
	}
	st := &machineMemState{}

	// Single-sample Warning spike followed by Normal -> stays Normal.
	_, lvl, _ := st.recordSample(sample(13), now, "")
	if lvl != memLevelNormal {
		t.Fatalf("single warning sample should stay normal, got %s", lvl)
	}
	_, lvl, _ = st.recordSample(sample(30), now.Add(15*time.Second), "")
	if lvl != memLevelNormal {
		t.Fatalf("recovery after spike should stay normal, got %s", lvl)
	}

	// 2 consecutive Warning samples -> enters Warning.
	st.recordSample(sample(13), now.Add(30*time.Second), "")
	_, lvl, changed := st.recordSample(sample(12), now.Add(45*time.Second), "")
	if lvl != memLevelWarning || !changed {
		t.Fatalf("2nd warning sample got (%s, changed=%v), want (warning, true)", lvl, changed)
	}

	// Warning hysteresis: at 16 GiB (above 15% enter, below 19% exit) stays Warning.
	_, lvl, _ = st.recordSample(sample(16), now.Add(60*time.Second), "")
	_, lvl2, _ := st.recordSample(sample(17), now.Add(75*time.Second), "")
	if lvl != memLevelWarning || lvl2 != memLevelWarning {
		t.Fatalf("warning hysteresis failed: %s / %s", lvl, lvl2)
	}

	// 2 consecutive Critical samples (<8%) -> enters Critical.
	_, lvl, _ = st.recordSample(sample(6), now.Add(90*time.Second), "")
	if lvl != memLevelWarning {
		t.Fatalf("1st critical sample must not jump immediately, got %s", lvl)
	}
	_, lvl, changed = st.recordSample(sample(5), now.Add(105*time.Second), "")
	if lvl != memLevelCritical || !changed {
		t.Fatalf("2nd critical sample got (%s, changed=%v), want (critical, true)", lvl, changed)
	}

	// Critical hysteresis: at 10% (above 8% enter, below 12% exit) stays Critical indefinitely.
	for i := 0; i < 4; i++ {
		_, lvl, _ = st.recordSample(sample(10), now.Add(time.Duration(120+15*i)*time.Second), "")
		if lvl != memLevelCritical {
			t.Fatalf("critical hysteresis broke at 10%% (iter %d): got %s", i, lvl)
		}
	}

	// Recovery to 13% (>=12% crit exit, <15% warn enter): needs 2 samples to step down to Warning.
	_, lvl, _ = st.recordSample(sample(13), now.Add(200*time.Second), "")
	if lvl != memLevelCritical {
		t.Fatalf("1st recovery sample should still hold critical, got %s", lvl)
	}
	_, lvl, _ = st.recordSample(sample(13), now.Add(215*time.Second), "")
	if lvl != memLevelWarning {
		t.Fatalf("2nd recovery sample (13%%) should step down to warning, got %s", lvl)
	}

	// Recovery to 25% (>=19% warn exit): 2 samples return to Normal.
	st.recordSample(sample(25), now.Add(230*time.Second), "")
	_, lvl, _ = st.recordSample(sample(25), now.Add(245*time.Second), "")
	if lvl != memLevelNormal {
		t.Fatalf("2nd full-recovery sample should return to normal, got %s", lvl)
	}

	// Fast escalation: Normal -> Warning(1) -> Critical(2) promotes Warning immediately & Critical on 3rd.
	st2 := &machineMemState{}
	_, lvl, _ = st2.recordSample(sample(13), now, "")
	if lvl != memLevelNormal {
		t.Fatalf("sample 1 want normal, got %s", lvl)
	}
	_, lvl, _ = st2.recordSample(sample(6), now.Add(15*time.Second), "")
	if lvl != memLevelWarning {
		t.Fatalf("Normal->Warn->Crit sample 2 should confirm warning, got %s", lvl)
	}
	_, lvl, _ = st2.recordSample(sample(6), now.Add(30*time.Second), "")
	if lvl != memLevelCritical {
		t.Fatalf("sample 3 critical should confirm critical, got %s", lvl)
	}
}

func TestMemGuardNodeEndpointAndRemoteCacheFailOpen(t *testing.T) {
	stubMemGuardGlobals(t)
	memGuardReadHostMemory = func() (HostMemorySample, bool) {
		return HostMemorySample{TotalBytes: 64 * herdrGiB, AvailableBytes: 32 * herdrGiB, OS: "linux"}, true
	}
	memGuardReadTreeRSS = func(pids []int) map[int]uint64 {
		out := map[int]uint64{}
		for _, p := range pids {
			out[p] = uint64(p) * herdrMiB
		}
		return out
	}

	nodeSrv := &Server{}
	nodeTS := httptest.NewServer(nodeSrv.NodeRoutes())
	defer nodeTS.Close()

	// 1) GET /api/node/memory + optional ?pids=...
	resp, err := http.Get(nodeTS.URL + "/api/node/memory?pids=100,250,bad,-1")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/node/memory status=%d, want 200", resp.StatusCode)
	}
	var body nodeMemoryResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.TotalBytes != 64*herdrGiB || body.AvailableBytes != 32*herdrGiB || body.TreeRSS[100] != 100*herdrMiB || body.TreeRSS[250] != 250*herdrMiB {
		t.Fatalf("unexpected /api/node/memory response: %+v", body)
	}

	// 2) Hub remote fetch via tunnel client + never holding lock during slow HTTP (fail-open).
	blockCh := make(chan struct{})
	inHandler := make(chan struct{}, 1)
	slowTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case inHandler <- struct{}{}:
		default:
		}
		select {
		case <-blockCh:
		case <-r.Context().Done():
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer slowTS.Close()
	defer close(blockCh)

	redirectClient := &http.Client{
		Transport: memGuardRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			cp := req.Clone(req.Context())
			cp.URL.Scheme = "http"
			cp.URL.Host = strings.TrimPrefix(slowTS.URL, "http://")
			return http.DefaultTransport.RoundTrip(cp)
		}),
	}

	_, sp := newWorkerGCTestEnv(t, &gcMockNode{}, map[string]*gcMockNode{"remote-a": {}})
	sp.s.herdr.remote["remote-a"].client = redirectClient

	// First check on uncached remote-a triggers async fetch and immediately fails open without blocking.
	start := time.Now()
	if err := sp.checkMachineMemoryForSpawn(sp.s.herdr.remote["remote-a"]); err != nil {
		t.Fatalf("uncached remote check must fail open, got: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("checkMachineMemoryForSpawn blocked for %v while remote HTTP was in flight", elapsed)
	}
	// While slow HTTP is in-flight, a second check must ALSO return immediately (no lock held over HTTP).
	select {
	case <-inHandler:
	case <-time.After(2 * time.Second):
		t.Fatal("background remote memory fetch never reached handler")
	}
	start2 := time.Now()
	if err := sp.checkMachineMemoryForSpawn(sp.s.herdr.remote["remote-a"]); err != nil {
		t.Fatalf("concurrent check during slow HTTP must fail open, got: %v", err)
	}
	if elapsed := time.Since(start2); elapsed > 200*time.Millisecond {
		t.Fatalf("concurrent check blocked on lock during HTTP (%v)", elapsed)
	}
}

type memGuardRoundTripFunc func(*http.Request) (*http.Response, error)

func (f memGuardRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMemGuardSpawnCircuitBreaker(t *testing.T) {
	resetHistoryForTest(t)
	now := time.Now().UTC().Truncate(time.Second)
	local := &gcMockNode{}
	remote := &gcMockNode{}
	_, sp := newWorkerGCTestEnv(t, local, map[string]*gcMockNode{"box2": remote})
	sp.nowFn = func() time.Time { return now }

	// Drive local machine into confirmed Critical (2 consecutive samples < 8%).
	critSample := HostMemorySample{TotalBytes: 64 * herdrGiB, AvailableBytes: 3 * herdrGiB}
	sp.memGuard.readHostFn = func() (HostMemorySample, bool) { return critSample, true }
	sp.evaluateMachineMemory(context.Background(), "", "hub", nil, map[string]bool{"": true}, now)
	sp.evaluateMachineMemory(context.Background(), "", "hub", nil, map[string]bool{"": true}, now.Add(15*time.Second))
	sp.nowFn = func() time.Time { return now.Add(20 * time.Second) }

	// Spawn targeting local ("") must be circuit-broken with clear actionable error.
	if _, _, err := sp.SpawnWithTopic("claude", sp.dir, "heavy job", mainThread, "wk-blocked", "", routerName, "", "", "", false, "", "", ""); err == nil {
		t.Fatal("expected SpawnWithTopic on Critical machine to be circuit-broken")
	} else if !strings.Contains(err.Error(), "memory critical") || !strings.Contains(err.Error(), "collie stop") {
		t.Fatalf("unexpected circuit-breaker error message: %v", err)
	}

	// Healthy peer machine "box2" must still allow spawns normally.
	w, started, err := sp.SpawnWithTopic("claude", sp.dir, "ok job", mainThread, "wk-box2", "", routerName, "box2", "", "", false, "", "", "")
	if err != nil {
		t.Fatalf("healthy peer machine spawn failed: %v", err)
	}
	if w.Machine != "box2" {
		t.Fatalf("spawned machine = %q, want box2", w.Machine)
	}
	<-started

	// Recover local machine with 2 samples >= 12% -> circuit breaker re-opens.
	okSample := HostMemorySample{TotalBytes: 64 * herdrGiB, AvailableBytes: 20 * herdrGiB}
	sp.memGuard.readHostFn = func() (HostMemorySample, bool) { return okSample, true }
	sp.evaluateMachineMemory(context.Background(), "", "hub", nil, map[string]bool{"": true}, now.Add(35*time.Second))
	sp.evaluateMachineMemory(context.Background(), "", "hub", nil, map[string]bool{"": true}, now.Add(50*time.Second))
	sp.nowFn = func() time.Time { return now.Add(55 * time.Second) }

	w2, started2, err := sp.SpawnWithTopic("claude", sp.dir, "recovered job", mainThread, "wk-ok", "", routerName, "", "", "", false, "", "", "")
	if err != nil {
		t.Fatalf("spawn after recovery failed: %v", err)
	}
	if w2.Name != "wk-ok" {
		t.Fatalf("unexpected recovered worker: %+v", w2)
	}
	<-started2
}

func newRSSMockConn(base *gcMockNode, shellPIDs map[string]int) *herdrConn {
	var mu sync.Mutex
	return &herdrConn{
		dial: func(ctx context.Context) (net.Conn, error) {
			c1, c2 := net.Pipe()
			go func() {
				defer c2.Close()
				line, err := bufio.NewReader(c2).ReadBytes('\n')
				if err != nil {
					return
				}
				var req struct {
					ID     string         `json:"id"`
					Method string         `json:"method"`
					Params map[string]any `json:"params"`
				}
				_ = json.Unmarshal(line, &req)
				var res any
				var herr error
				if req.Method == "pane.process_info" {
					pidStr, _ := req.Params["pane_id"].(string)
					mu.Lock()
					spid := shellPIDs[pidStr]
					mu.Unlock()
					res = map[string]any{"process_info": map[string]any{"pane_id": pidStr, "shell_pid": spid}}
				} else {
					res, herr = base.handle(req.Method, req.Params)
				}
				env := map[string]any{"id": req.ID}
				if herr != nil {
					if he, ok := herr.(*HerdrError); ok {
						env["error"] = he
					} else {
						return
					}
				} else {
					env["result"] = res
				}
				b, _ := json.Marshal(env)
				_, _ = c2.Write(append(b, '\n'))
			}()
			return c1, nil
		},
	}
}

func TestMemGuardWarningAndCriticalEndToEnd(t *testing.T) {
	resetHistoryForTest(t)
	now := time.Now().UTC().Truncate(time.Second)
	mkTime := func(d time.Duration) *time.Time { ts := now.Add(-d); return &ts }

	local := &gcMockNode{panes: []gcMockPane{
		{name: "wk-1", paneID: "w1:p1", wsID: "w1", kind: "claude", status: "idle", sess: "s1", screen: "> "},
		{name: "wk-2", paneID: "w2:p1", wsID: "w2", kind: "claude", status: "done", sess: "s2", screen: "> "},
		{name: "wk-3", paneID: "w3:p1", wsID: "w3", kind: "claude", status: "idle", sess: "s3", screen: "> "},
		{name: "wk-45s", paneID: "w4:p1", wsID: "w4", kind: "claude", status: "idle", sess: "s4", screen: "> "},
		{name: "wk-busy", paneID: "w5:p1", wsID: "w5", kind: "claude", status: "working", sess: "s5", screen: "Working"},
	}}
	_, sp := newWorkerGCTestEnv(t, local, nil)
	sp.s.herdr.local.conn = newRSSMockConn(local, map[string]int{
		"w1:p1": 101, "w2:p1": 102, "w3:p1": 103, "w4:p1": 104, "w5:p1": 105,
	})
	sp.st.Settings.NotifyWebhook = "http://127.0.0.1:1/noop"
	sp.st.Workers = map[string]*Worker{
		"wk-1":    {Name: "wk-1", Kind: "claude", PaneID: "w1:p1", WorkspaceID: "w1", CreatedBy: "collie", CreatedAt: now.Add(-15 * time.Minute), Status: "idle", IdleSince: mkTime(5 * time.Minute), Session: "s1"},
		"wk-2":    {Name: "wk-2", Kind: "claude", PaneID: "w2:p1", WorkspaceID: "w2", CreatedBy: "collie", CreatedAt: now.Add(-15 * time.Minute), Status: "done", IdleSince: mkTime(4 * time.Minute), Session: "s2"},
		"wk-3":    {Name: "wk-3", Kind: "claude", PaneID: "w3:p1", WorkspaceID: "w3", CreatedBy: "collie", CreatedAt: now.Add(-15 * time.Minute), Status: "idle", IdleSince: mkTime(3 * time.Minute), Session: "s3"},
		"wk-45s":  {Name: "wk-45s", Kind: "claude", PaneID: "w4:p1", WorkspaceID: "w4", CreatedBy: "collie", CreatedAt: now.Add(-15 * time.Minute), Status: "idle", IdleSince: mkTime(45 * time.Second), Session: "s4"},
		"wk-busy": {Name: "wk-busy", Kind: "claude", PaneID: "w5:p1", WorkspaceID: "w5", CreatedBy: "collie", CreatedAt: now.Add(-15 * time.Minute), Status: "working", Session: "s5"},
	}

	ctx := context.Background()
	live, answered, _ := sp.liveAgentsWithStatus(ctx)

	// 1) Warning (2 consecutive samples at 12% of 64 GiB): hibernates ALL 3 idle >=2m workers
	//    (skipping max-2 cap), keeps wk-45s (<2m) & wk-busy, emits 1 alert + 1 router hint.
	warnSample := HostMemorySample{TotalBytes: 64 * herdrGiB, AvailableBytes: 7 * herdrGiB}
	sp.memGuard.readHostFn = func() (HostMemorySample, bool) { return warnSample, true }
	sp.memGuard.readTreeRSSFn = func(pids []int) map[int]uint64 {
		return map[int]uint64{104: 2 * herdrGiB, 105: 9 * herdrGiB}
	}
	sp.evaluateMachineMemory(ctx, "", "hub", live, answered, now)
	sp.evaluateMachineMemory(ctx, "", "hub", live, answered, now.Add(15*time.Second))

	waitIdle := func(names ...string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			sp.mu.Lock()
			allDone := !sp.gc.running
			for _, n := range names {
				if !sp.st.Workers[n].Ended {
					allDone = false
				}
			}
			sp.mu.Unlock()
			if allDone {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for emergency GC of %v", names)
	}
	waitIdle("wk-1", "wk-2", "wk-3")
	if sp.st.Workers["wk-45s"].Ended || sp.st.Workers["wk-busy"].Ended {
		t.Fatalf("warning 2m GC touched wrong workers: wk-45s=%v wk-busy=%v", sp.st.Workers["wk-45s"].Ended, sp.st.Workers["wk-busy"].Ended)
	}

	// Repeat Warning within 15m cooldown must NOT emit duplicate alert or trigger.
	sp.evaluateMachineMemory(ctx, "", "hub", live, answered, now.Add(30*time.Second))
	sp.mu.Lock()
	warnEntries, warnTrigs := 0, 0
	for _, e := range sp.st.Entries {
		if e.Ref == memGuardRef {
			warnEntries++
		}
	}
	for _, tr := range sp.st.Triggers {
		if tr.From == memGuardRef {
			warnTrigs++
		}
	}
	sp.mu.Unlock()
	if warnEntries != 1 || warnTrigs != 1 {
		t.Fatalf("warning alert/cooldown mismatch: entries=%d trigs=%d, want 1/1", warnEntries, warnTrigs)
	}

	// 2) Critical (2 consecutive samples at 4 GiB / 64 GiB = 6.25%):
	//    hibernates wk-45s (>=30s), keeps wk-busy, emits high-priority alert with avail/total + Top Worker RSS!
	live2, answered2, _ := sp.liveAgentsWithStatus(ctx)
	critSample := HostMemorySample{TotalBytes: 64 * herdrGiB, AvailableBytes: 4 * herdrGiB}
	sp.memGuard.readHostFn = func() (HostMemorySample, bool) { return critSample, true }
	sp.evaluateMachineMemory(ctx, "", "hub", live2, answered2, now.Add(45*time.Second))
	sp.evaluateMachineMemory(ctx, "", "hub", live2, answered2, now.Add(60*time.Second))
	waitIdle("wk-45s")
	if sp.st.Workers["wk-busy"].Ended {
		t.Fatal("working worker below hard RSS must not be stopped by emergency GC")
	}

	sp.mu.Lock()
	var critEntry *Entry
	for _, e := range sp.st.Entries {
		if e.Ref == memGuardRef && e.Tone == "error" && e.Check {
			critEntry = e
		}
	}
	sp.mu.Unlock()
	if critEntry == nil {
		t.Fatal("expected high-priority Critical alert entry (tone=error, check=true)")
	}
	if !strings.Contains(critEntry.Text, "4.0 GiB / 64.0 GiB") || !strings.Contains(critEntry.Text, "wk-busy 9.0 GiB") {
		t.Fatalf("critical alert missing avail/total or Top Worker RSS summary: %q", critEntry.Text)
	}
}

func TestMemGuardProcessTreeRSSAndRunawayStop(t *testing.T) {
	resetHistoryForTest(t)

	// 1) Linux /proc multi-level tree aggregation.
	t.Run("linux_proc_tree_rss", func(t *testing.T) {
		stubMemGuardGlobals(t)
		proc := t.TempDir()
		memGuardGOOS = "linux"
		memGuardProcRoot = proc
		mk := func(pid, ppid int, rssKB int) {
			d := filepath.Join(proc, strconv.Itoa(pid))
			_ = os.MkdirAll(d, 0o755)
			body := "Name:\tp\nPPid:\t" + strconv.Itoa(ppid) + "\nVmRSS:\t" + strconv.Itoa(rssKB) + " kB\n"
			_ = os.WriteFile(filepath.Join(d, "status"), []byte(body), 0o600)
		}
		mk(100, 1, 1024)   // worker-a shell: 1 MiB
		mk(101, 100, 4096) // worker-a agent: 4 MiB
		mk(102, 101, 8192) // worker-a child: 8 MiB -> total 13 MiB
		mk(200, 1, 2048)   // unrelated process: 2 MiB
		got := readProcessTreeRSSMap([]int{100})
		if got[100] != 13*herdrMiB {
			t.Fatalf("linux tree RSS = %d, want %d", got[100], 13*herdrMiB)
		}
	})

	// 2) macOS ps process tree aggregation (plus cycle safety).
	t.Run("darwin_ps_tree_rss", func(t *testing.T) {
		ch, rss := parsePSProcessTree("  500 1 2048\n  501 500 10240\n  502 501 4096\n  600 1 9999\n")
		got := aggregateTreeRSS([]int{500}, ch, rss)
		if got[500] != 16*herdrMiB {
			t.Fatalf("darwin tree RSS = %d, want %d", got[500], 16*herdrMiB)
		}
	})

	// 3) Soft warn only vs Hard stop (Critical + hard threshold, and explicit COLLIE_WORKER_RSS_MAX).
	t.Run("soft_warn_vs_hard_stop_rules", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Second)
		local := &gcMockNode{panes: []gcMockPane{
			{name: "wk-big", paneID: "w1:p1", wsID: "w1", kind: "claude", status: "working", sess: "sess-big", screen: "Working"},
			{name: "wk-manual", paneID: "w2:p1", wsID: "w2", kind: "claude", status: "working", sess: "sess-man", screen: "Working"},
		}}
		srv, sp := newWorkerGCTestEnv(t, local, nil)
		sp.s.herdr.local.conn = newRSSMockConn(local, map[string]int{"w1:p1": 1001, "w2:p1": 1002})
		sp.memGuard.rssNormalInt = -1
		sp.st.Workers = map[string]*Worker{
			"wk-big":    {Name: "wk-big", Kind: "claude", PaneID: "w1:p1", WorkspaceID: "w1", CreatedBy: "collie", CreatedAt: now.Add(-10 * time.Minute), Status: "working", Session: "sess-big"},
			"wk-manual": {Name: "wk-manual", Kind: "claude", PaneID: "w2:p1", WorkspaceID: "w2", CreatedBy: "you", CreatedAt: now.Add(-10 * time.Minute), Status: "working", Session: "sess-man"},
		}
		ctx := context.Background()
		live, answered, _ := sp.liveAgentsWithStatus(ctx)

		// 64 GiB host: soft = min(30%=19.2G, 48G) = 19.2G; hard = min(50%=32G, 64G) = 32G.
		// Host is Normal (avail 40 GiB), wk-big uses 35 GiB (> soft & > default hard, but host NOT Critical!).
		// Must ONLY emit soft warning, MUST NOT stop wk-big!
		normalSample := HostMemorySample{TotalBytes: 64 * herdrGiB, AvailableBytes: 40 * herdrGiB}
		sp.memGuard.readHostFn = func() (HostMemorySample, bool) { return normalSample, true }
		sp.memGuard.readTreeRSSFn = func(pids []int) map[int]uint64 {
			return map[int]uint64{1001: 35 * herdrGiB, 1002: 35 * herdrGiB}
		}
		sp.memGuard.getenvFn = func(string) string { return "" }
		sp.evaluateMachineMemory(ctx, "", "hub", live, answered, now)
		if sp.st.Workers["wk-big"].Stopped || sp.st.Workers["wk-manual"].Stopped {
			t.Fatal("default hard RSS threshold must NOT stop workers while host is Normal")
		}
		sp.mu.Lock()
		softCount := 0
		for _, e := range sp.st.Entries {
			if e.Ref == memGuardRef && strings.Contains(e.Text, "仅告警未自动停止") {
				softCount++
			}
		}
		sp.mu.Unlock()
		if softCount == 0 {
			t.Fatal("expected soft RSS warning entry while host is Normal")
		}

		// Now drive host to Critical (2 samples at 3 GiB / 64 GiB):
		// wk-big (managed, 35 GiB >= 32 GiB hard) MUST be auto-stopped & archived;
		// wk-manual (manual CreatedBy="you") MUST remain untouched!
		critSample := HostMemorySample{TotalBytes: 64 * herdrGiB, AvailableBytes: 3 * herdrGiB}
		sp.memGuard.readHostFn = func() (HostMemorySample, bool) { return critSample, true }
		sp.evaluateMachineMemory(ctx, "", "hub", live, answered, now.Add(15*time.Second))
		sp.evaluateMachineMemory(ctx, "", "hub", live, answered, now.Add(30*time.Second))
		if !sp.st.Workers["wk-big"].Stopped || !sp.st.Workers["wk-big"].Ended {
			t.Fatalf("expected runaway managed worker wk-big to be auto-stopped in Critical: %+v", sp.st.Workers["wk-big"])
		}
		if sp.st.Workers["wk-manual"].Stopped {
			t.Fatal("manual worker wk-manual must NOT be auto-stopped by RSS guard")
		}
		if e := srv.findEndedByName("wk-big"); e == nil || e.Session != "sess-big" {
			t.Fatalf("runaway worker wk-big was not archived before stopping: %+v", e)
		}

		// Explicit COLLIE_WORKER_RSS_MAX stops runaway managed worker even while host is Normal.
		local2 := &gcMockNode{panes: []gcMockPane{
			{name: "wk-cap", paneID: "w9:p1", wsID: "w9", kind: "claude", status: "working", sess: "sess-cap", screen: "Working"},
		}}
		srv2, sp2 := newWorkerGCTestEnv(t, local2, nil)
		sp2.s.herdr.local.conn = newRSSMockConn(local2, map[string]int{"w9:p1": 2001})
		sp2.memGuard.rssNormalInt = -1
		sp2.st.Workers = map[string]*Worker{
			"wk-cap": {Name: "wk-cap", Kind: "claude", PaneID: "w9:p1", WorkspaceID: "w9", CreatedBy: "collie", CreatedAt: now.Add(-5 * time.Minute), Status: "working", Session: "sess-cap"},
		}
		sp2.memGuard.readHostFn = func() (HostMemorySample, bool) { return normalSample, true }
		sp2.memGuard.readTreeRSSFn = func(pids []int) map[int]uint64 { return map[int]uint64{2001: 12 * herdrGiB} }
		sp2.memGuard.getenvFn = func(k string) string {
			if k == workerRSSMaxEnv {
				return "10G"
			}
			return ""
		}
		liveCap, ansCap, _ := sp2.liveAgentsWithStatus(ctx)
		sp2.evaluateMachineMemory(ctx, "", "hub", liveCap, ansCap, now)
		if !sp2.st.Workers["wk-cap"].Stopped || srv2.findEndedByName("wk-cap") == nil {
			t.Fatalf("explicit COLLIE_WORKER_RSS_MAX did not stop & archive wk-cap: %+v", sp2.st.Workers["wk-cap"])
		}
	})
}
