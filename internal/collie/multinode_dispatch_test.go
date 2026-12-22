package collie

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func stubLocalAgentList(t *testing.T, agents []string) {
	t.Helper()
	localAgentList.Lock()
	origList := localAgentList.list
	origAt := localAgentList.at
	origBusy := localAgentList.busy
	localAgentList.list = agents
	localAgentList.at = time.Now()
	localAgentList.busy = false
	localAgentList.Unlock()
	t.Cleanup(func() {
		localAgentList.Lock()
		localAgentList.list = origList
		localAgentList.at = origAt
		localAgentList.busy = origBusy
		localAgentList.Unlock()
	})
}

func stubMemGuardNumCPU(t *testing.T, n int) {
	t.Helper()
	orig := memGuardNumCPU
	memGuardNumCPU = func() int { return n }
	t.Cleanup(func() { memGuardNumCPU = orig })
}

func TestEffectiveCPUsCgroupV2V1AndLoadAvg(t *testing.T) {
	t.Run("cgroup_v2_cpu_max_parsing_and_hierarchy", func(t *testing.T) {
		cases := []struct {
			raw     string
			want    int
			limited bool
		}{
			{"800000 100000\n", 8, true},
			{"400000 100000", 4, true},
			{"250000 100000", 2, true},
			{"50000 100000", 1, true}, // < 1 core clamps to 1
			{"max 100000\n", 0, false},
			{"0 100000", 0, false},
			{"800000 0", 0, false},
			{"invalid", 0, false},
			{"", 0, false},
		}
		for _, tc := range cases {
			got, ok := parseCgroupV2CPUMax(tc.raw)
			if got != tc.want || ok != tc.limited {
				t.Errorf("parseCgroupV2CPUMax(%q) = (%d, %v), want (%d, %v)", tc.raw, got, ok, tc.want, tc.limited)
			}
		}

		// 128-core host capped by nested cgroup v2 parent (4c) when child is "max".
		proc := t.TempDir()
		cg := t.TempDir()
		if err := os.MkdirAll(filepath.Join(proc, "self"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, "self", "cgroup"), []byte("0::/kubepods/pod1/c1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(cg, "kubepods", "pod1", "c1"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cg, "kubepods", "pod1", "cpu.max"), []byte("400000 100000\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cg, "kubepods", "pod1", "c1", "cpu.max"), []byte("max 100000\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readEffectiveCPUs("linux", proc, cg, 128); got != 4 {
			t.Fatalf("readEffectiveCPUs(v2 parent=4c, host=128) = %d, want 4", got)
		}

		// Tighter child cap (2c) wins over parent cap (4c).
		if err := os.WriteFile(filepath.Join(cg, "kubepods", "pod1", "c1", "cpu.max"), []byte("200000 100000\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readEffectiveCPUs("linux", proc, cg, 128); got != 2 {
			t.Fatalf("readEffectiveCPUs(v2 child=2c, parent=4c) = %d, want 2", got)
		}

		// Quota higher than hostCPUs still respects hostCPUs.
		if err := os.WriteFile(filepath.Join(cg, "kubepods", "pod1", "cpu.max"), []byte("max 100000\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cg, "kubepods", "pod1", "c1", "cpu.max"), []byte("3200000 100000\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readEffectiveCPUs("linux", proc, cg, 8); got != 8 {
			t.Fatalf("readEffectiveCPUs(v2 quota=32c, host=8) = %d, want 8", got)
		}

		// Non-Linux ignores Linux cgroup files.
		if got := readEffectiveCPUs("darwin", proc, cg, 10); got != 10 {
			t.Fatalf("readEffectiveCPUs(darwin, host=10) = %d, want 10", got)
		}
	})

	t.Run("cgroup_v1_cfs_quota_and_period", func(t *testing.T) {
		if got, ok := parseCgroupV1CPUQuota("800000\n", "100000\n"); !ok || got != 8 {
			t.Fatalf("parseCgroupV1CPUQuota(800000/100000) = (%d, %v), want (8, true)", got, ok)
		}
		if got, ok := parseCgroupV1CPUQuota("-1\n", "100000\n"); ok || got != 0 {
			t.Fatalf("parseCgroupV1CPUQuota(-1/100000) = (%d, %v), want (0, false)", got, ok)
		}
		if got, ok := parseCgroupV1CPUQuota("50000", "100000"); !ok || got != 1 {
			t.Fatalf("parseCgroupV1CPUQuota(50000/100000) = (%d, %v), want (1, true)", got, ok)
		}

		proc := t.TempDir()
		cg := t.TempDir()
		if err := os.MkdirAll(filepath.Join(proc, "self"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, "self", "cgroup"), []byte("5:cpu,cpuacct:/docker/abc123\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		// Simulate container bind-mounted cgroup v1 where quota sits at cpu,cpuacct root.
		v1Dir := filepath.Join(cg, "cpu,cpuacct")
		if err := os.MkdirAll(v1Dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(v1Dir, "cpu.cfs_quota_us"), []byte("800000\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(v1Dir, "cpu.cfs_period_us"), []byte("100000\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readEffectiveCPUs("linux", proc, cg, 64); got != 8 {
			t.Fatalf("readEffectiveCPUs(v1 root bind-mount=8c, host=64) = %d, want 8", got)
		}

		// Nested docker cgroup path overrides with tighter quota (4c).
		nested := filepath.Join(v1Dir, "docker", "abc123")
		if err := os.MkdirAll(nested, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(nested, "cpu.cfs_quota_us"), []byte("400000\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(nested, "cpu.cfs_period_us"), []byte("100000\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readEffectiveCPUs("linux", proc, cg, 64); got != 4 {
			t.Fatalf("readEffectiveCPUs(v1 nested=4c, host=64) = %d, want 4", got)
		}
	})

	t.Run("loadavg_linux_and_darwin_parsing", func(t *testing.T) {
		if v, ok := parseLinuxLoadAvg("7.82 6.10 5.40 4/512 98765\n"); !ok || v != 7.82 {
			t.Fatalf("parseLinuxLoadAvg valid = (%v, %v), want (7.82, true)", v, ok)
		}
		if v, ok := parseLinuxLoadAvg("0.00 0.00 0.00 1/100 42\n"); !ok || v != 0 {
			t.Fatalf("parseLinuxLoadAvg zero = (%v, %v), want (0, true)", v, ok)
		}
		for _, bad := range []string{"", "bad", "-1.0 0.0 0.0", "NaN 0.0 0.0", "Inf 0.0 0.0", "1.2"} {
			if v, ok := parseLinuxLoadAvg(bad); ok || v != 0 {
				t.Errorf("parseLinuxLoadAvg(%q) = (%v, %v), want (0, false)", bad, v, ok)
			}
		}

		if v, ok := parseDarwinLoadAvg("{ 1.25 1.50 1.75 }\n"); !ok || v != 1.25 {
			t.Fatalf("parseDarwinLoadAvg valid = (%v, %v), want (1.25, true)", v, ok)
		}
		if v, ok := parseDarwinLoadAvg("{ 0.00 0.00 0.00 }\n"); !ok || v != 0 {
			t.Fatalf("parseDarwinLoadAvg zero = (%v, %v), want (0, true)", v, ok)
		}
		for _, bad := range []string{"", "34359738368\n", "{ bad 1.0 1.0 }", "{ -0.5 0.0 0.0 }"} {
			if v, ok := parseDarwinLoadAvg(bad); ok || v != 0 {
				t.Errorf("parseDarwinLoadAvg(%q) = (%v, %v), want (0, false)", bad, v, ok)
			}
		}
	})

	t.Run("readHostMemory_populates_cpus_and_load1_cross_platform", func(t *testing.T) {
		stubMemGuardGlobals(t)
		stubMemGuardNumCPU(t, 128)
		proc := t.TempDir()
		cg := t.TempDir()
		memGuardGOOS = "linux"
		memGuardProcRoot = proc
		memGuardCgroupRoot = cg

		meminfo := "MemTotal: 33554432 kB\nMemAvailable: 14680064 kB\n"
		if err := os.WriteFile(filepath.Join(proc, "meminfo"), []byte(meminfo), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, "loadavg"), []byte("7.80 5.10 3.20 3/400 1234\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(proc, "self"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, "self", "cgroup"), []byte("0::/\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cg, "cpu.max"), []byte("800000 100000\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		s, ok := readHostMemory()
		if !ok {
			t.Fatal("readHostMemory() on linux returned false")
		}
		if s.EffectiveCPUs != 8 || s.Load1 != 7.8 || !s.Load1Sampled {
			t.Fatalf("linux sample = %+v, want EffectiveCPUs=8 Load1=7.8 Load1Sampled=true", s)
		}

		// Corrupt /proc/loadavg degrades gracefully to 0/unsampled without failing memory read.
		if err := os.WriteFile(filepath.Join(proc, "loadavg"), []byte("corrupt\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		s2, ok2 := readHostMemory()
		if !ok2 || s2.EffectiveCPUs != 8 || s2.Load1 != 0 || s2.Load1Sampled {
			t.Fatalf("linux corrupt loadavg sample = (%+v, %v), want ok=true EffectiveCPUs=8 Load1=0 Load1Sampled=false", s2, ok2)
		}

		// Darwin sysctl -n vm.loadavg success & graceful failure.
		memGuardGOOS = "darwin"
		stubMemGuardNumCPU(t, 12)
		loadFail := false
		memGuardRunCmd = func(ctx context.Context, name string, args ...string) ([]byte, error) {
			switch name {
			case "sysctl":
				if len(args) >= 2 && args[1] == "vm.loadavg" {
					if loadFail {
						return nil, errors.New("sysctl failed")
					}
					return []byte("{ 2.45 2.10 1.80 }\n"), nil
				}
				return []byte(strconv.FormatUint(32*herdrGiB, 10) + "\n"), nil
			case "vm_stat":
				return []byte("Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages free: 65536.\n"), nil
			default:
				return nil, errors.New("unexpected")
			}
		}
		sd, okd := readHostMemory()
		if !okd || sd.EffectiveCPUs != 12 || sd.Load1 != 2.45 || !sd.Load1Sampled {
			t.Fatalf("darwin sample = (%+v, %v), want EffectiveCPUs=12 Load1=2.45 Load1Sampled=true", sd, okd)
		}
		loadFail = true
		sd2, okd2 := readHostMemory()
		if !okd2 || sd2.EffectiveCPUs != 12 || sd2.Load1 != 0 || sd2.Load1Sampled {
			t.Fatalf("darwin loadavg-failure sample = (%+v, %v), want ok=true EffectiveCPUs=12 Load1=0 Load1Sampled=false", sd2, okd2)
		}
	})
}

func TestMemGuardSamplesHubAndRemoteNodeMetrics(t *testing.T) {
	stubMemGuardGlobals(t)

	// Remote node serves extended HostMemorySample over existing GET /api/node/memory.
	memGuardReadHostMemory = func() (HostMemorySample, bool) {
		return HostMemorySample{
			TotalBytes:     32 * herdrGiB,
			AvailableBytes: 25 * herdrGiB,
			EffectiveCPUs:  8,
			Load1:          0.2,
			Load1Sampled:   true,
			OS:             "linux",
		}, true
	}
	nodeSrv := &Server{}
	nodeTS := httptest.NewServer(nodeSrv.NodeRoutes())
	defer nodeTS.Close()

	sp, _, _ := newPendingTestEnv(t)
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	sp.nowFn = func() time.Time { return now }
	sp.memGuard.readHostFn = func() (HostMemorySample, bool) {
		return HostMemorySample{
			TotalBytes:     32 * herdrGiB,
			AvailableBytes: 14 * herdrGiB,
			EffectiveCPUs:  8,
			Load1:          7.8,
			Load1Sampled:   true,
			OS:             "linux",
		}, true
	}

	h := newHerdr("", "hub-host", sp.dir)
	h.attach(&Machine{
		ID:     "dev2",
		Name:   "dev2",
		Home:   "/home/dev",
		Online: true,
		client: rewriteHostClient(nodeTS),
	})
	sp.s.herdr = h

	sp.maybeRunMemGuard(context.Background(), nil, nil, now)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		snaps := sp.snapshotMachineMetrics()
		if snaps[""].valid && snaps["dev2"].valid {
			if snaps[""].sample.EffectiveCPUs != 8 || snaps[""].sample.Load1 != 7.8 {
				t.Fatalf("hub cached sample = %+v", snaps[""].sample)
			}
			if snaps["dev2"].sample.EffectiveCPUs != 8 || snaps["dev2"].sample.Load1 != 0.2 || !snaps["dev2"].sample.Load1Sampled {
				t.Fatalf("dev2 cached sample = %+v", snaps["dev2"].sample)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for hub and remote node metrics to populate: %+v", sp.snapshotMachineMetrics())
}

func TestRouterMeterSingleVsMultiNode(t *testing.T) {
	t.Run("formatRouterMeter_single_node_unchanged_and_multinode_compact", func(t *testing.T) {
		base := routerMeter{
			Usage:     ctxUsage{Used: 84000, Window: 200000},
			RotateCap: 150000,
			Workers:   routerWorkerCounts{Known: true, Working: 3},
			Turn:      5,
		}
		wantSingle := "ctx 56% (84k/150k) · workers 3 working · turn 5"
		if got := formatRouterMeter(base); got != wantSingle {
			t.Fatalf("zero-nodes meter = %q, want %q", got, wantSingle)
		}

		// Only 1 node -> MUST NOT output "nodes".
		single := base
		single.Nodes = []routerNodeMeter{{Label: "hub", EffectiveCPUs: 8, Load1: 7.8, HasLoad1: true, AvailBytes: 14 * herdrGiB, HasMem: true, Working: 3}}
		if got := formatRouterMeter(single); got != wantSingle || strings.Contains(got, "nodes") {
			t.Fatalf("single-node meter leaked nodes: %q", got)
		}

		// 2+ nodes -> outputs compact nodes cold numbers.
		multi := base
		multi.Nodes = []routerNodeMeter{
			{Label: "hub", EffectiveCPUs: 8, Load1: 7.8, HasLoad1: true, AvailBytes: 14 * herdrGiB, HasMem: true, Working: 3},
			{Label: "dev2", EffectiveCPUs: 8, Load1: 0.2, HasLoad1: true, AvailBytes: 25 * herdrGiB, HasMem: true, Working: 0},
		}
		wantMulti := wantSingle + " · nodes hub(8c,load=7.8,avail=14G,w=3) dev2(8c,load=0.2,avail=25G,w=0)"
		if got := formatRouterMeter(multi); got != wantMulti {
			t.Fatalf("multi-node meter = %q, want %q", got, wantMulti)
		}

		// Genuine 0.0 load is displayed; unsampled legacy node omits cpus/load/avail cleanly.
		mixed := routerMeter{
			Workers: routerWorkerCounts{Known: true},
			Nodes: []routerNodeMeter{
				{Label: "hub", EffectiveCPUs: 8, Load1: 0, HasLoad1: true, AvailBytes: 20 * herdrGiB, HasMem: true, Working: 0},
				{Label: "legacy", Working: 1},
			},
		}
		wantMixed := "workers 0 · nodes hub(8c,load=0.0,avail=20G,w=0) legacy(w=1)"
		if got := formatRouterMeter(mixed); got != wantMixed {
			t.Fatalf("mixed-node meter = %q, want %q", got, wantMixed)
		}

		// Multi-node meter must keep router header/screen detectors clean.
		trig := &Trigger{ID: "t99001", Thread: mainThread, Source: "chat", From: "you", Text: "dispatch build", At: time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)}
		prompt := formatDeliverPromptWithMeter(routerName, false, "", 200, "collie", []*Trigger{trig}, multi)
		if !routerUserHasDeliveryHeaders(prompt, []string{"t99001"}) {
			t.Fatalf("routerUserHasDeliveryHeaders rejected multi-node prompt:\n%s", prompt)
		}
		if wall, hasWall, errMsg := inspectRouterScreen("❯ "+prompt+"\n❯ \n", []string{prompt}); hasWall || errMsg != "" {
			t.Fatalf("inspectRouterScreen false-positived on multi-node meter: hasWall=%v wall=%+v err=%q", hasWall, wall, errMsg)
		}
	})

	t.Run("end_to_end_deliver_suppresses_nodes_on_single_online_and_emits_on_multi_online", func(t *testing.T) {
		ctx := context.Background()
		_, sp, mock, _ := newRouterAckTestEnv(t, "claude", "idle", "❯ ", false)
		now := time.Now()
		sp.memGuard.mu.Lock()
		sp.memGuard.entryLocked("").recordSample(HostMemorySample{
			TotalBytes: 32 * herdrGiB, AvailableBytes: 14 * herdrGiB,
			EffectiveCPUs: 8, Load1: 7.8, Load1Sampled: true,
		}, now, "")
		sp.memGuard.entryLocked("dev2").recordSample(HostMemorySample{
			TotalBytes: 32 * herdrGiB, AvailableBytes: 25 * herdrGiB,
			EffectiveCPUs: 8, Load1: 0.2, Load1Sampled: true,
		}, now, "")
		sp.memGuard.mu.Unlock()

		// Attach an OFFLINE remote node -> still only 1 online machine -> NO nodes segment.
		sp.s.herdr.attach(&Machine{ID: "dev-off", Name: "dev-off", Home: "/home/dev", Online: false})
		sp.mu.Lock()
		sp.routerUsage = ctxUsage{Used: 40000, Window: 200000}
		sp.st.Workers["wk-hub-1"] = &Worker{Name: "wk-hub-1", Kind: "codex", Machine: "", Status: workerStatusWorking}
		sp.mu.Unlock()

		live := liveAgent{Name: routerName, Pane: mock.pane.paneID, Kind: "claude", Status: "idle", Ready: true}
		trig1 := sp.Ingest("chat", mainThread, "you", "single online check", "", "", "")
		sp.deliverWithLive(ctx, routerName, []*Trigger{trig1}, &live, false)

		prompts := mock.promptTexts()
		if len(prompts) != 1 {
			t.Fatalf("prompts = %d, want 1", len(prompts))
		}
		if strings.Contains(prompts[0], "nodes ") {
			t.Fatalf("single online hub + offline remote must not emit nodes:\n%s", prompts[0])
		}

		// Now bring dev2 online with 1 worker -> 2 online machines -> emits compact nodes!
		sp.s.herdr.attach(&Machine{ID: "dev2", Name: "dev2", Home: "/home/dev", Online: true})
		sp.mu.Lock()
		sp.routerPendingAck = nil
		sp.st.Workers["wk-hub-2"] = &Worker{Name: "wk-hub-2", Kind: "codex", Machine: "", Status: workerStatusStarting}
		sp.st.Workers["wk-dev2-1"] = &Worker{Name: "wk-dev2-1", Kind: "codex", Machine: "dev2", Status: workerStatusWorking}
		sp.mu.Unlock()

		trig2 := sp.Ingest("chat", mainThread, "you", "multi online check", "", "", "")
		sp.deliverWithLive(ctx, routerName, []*Trigger{trig2}, &live, false)

		prompts = mock.promptTexts()
		if len(prompts) != 2 {
			t.Fatalf("prompts = %d, want 2", len(prompts))
		}
		wantNodes := " · nodes hub(8c,load=7.8,avail=14G,w=2) dev2(8c,load=0.2,avail=25G,w=1)\n"
		if !strings.Contains(prompts[1], wantNodes) {
			t.Fatalf("multi-online prompt missing expected nodes %q:\n%s", wantNodes, prompts[1])
		}
	})
}

func TestCollieListMachinesAndWorkersDisplay(t *testing.T) {
	stubLocalAgentList(t, []string{"claude", "codex"})

	sp, _, _ := newPendingTestEnv(t)
	now := time.Now()
	h := newHerdr("", "main-hub", sp.dir)
	h.attach(&Machine{ID: "m-dev2", Name: "dev2", Home: "/home/bob", Agents: []string{"codex", "claude"}, Online: true})
	h.attach(&Machine{ID: "m-off", Name: "dev3", Home: "/home/ci", Agents: []string{"claude"}, Online: false})
	sp.s.herdr = h

	sp.memGuard.mu.Lock()
	sp.memGuard.entryLocked("").recordSample(HostMemorySample{
		TotalBytes: 32 * herdrGiB, AvailableBytes: 14 * herdrGiB,
		EffectiveCPUs: 8, Load1: 7.8, Load1Sampled: true,
	}, now, "")
	sp.memGuard.entryLocked("m-dev2").recordSample(HostMemorySample{
		TotalBytes: 32 * herdrGiB, AvailableBytes: 25 * herdrGiB,
		EffectiveCPUs: 8, Load1: 0.2, Load1Sampled: true,
	}, now, "")
	sp.memGuard.mu.Unlock()

	sp.mu.Lock()
	sp.st.Workers["wk-local"] = &Worker{Name: "wk-local", Kind: "codex", Machine: "", Status: workerStatusWorking, Thread: mainThread, Task: "build hub", CreatedAt: now}
	sp.st.Workers["wk-remote"] = &Worker{Name: "wk-remote", Kind: "codex", Machine: "m-dev2", Status: workerStatusWorking, Thread: mainThread, Task: "run tests", CreatedAt: now}
	sp.st.Workers["wk-idle"] = &Worker{Name: "wk-idle", Kind: "claude", Machine: "m-dev2", Status: workerStatusIdle, Thread: mainThread, Task: "done task", CreatedAt: now}
	sp.mu.Unlock()

	out := sp.List()
	findLine := func(prefix string) string {
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(line, prefix) {
				return line
			}
		}
		return ""
	}

	hubLine := findLine("  hub ")
	for _, want := range []string{"8c", "load=7.8", "avail=14G", "workers=1", "agents=claude,codex"} {
		if !strings.Contains(hubLine, want) {
			t.Errorf("hub machine line missing %q:\n%s", want, hubLine)
		}
	}
	dev2Line := findLine("  m-dev2 ")
	for _, want := range []string{"online", "dev2", "8c", "load=0.2", "avail=25G", "workers=1", "agents=codex,claude"} {
		if !strings.Contains(dev2Line, want) {
			t.Errorf("dev2 machine line missing %q:\n%s", want, dev2Line)
		}
	}
	offLine := findLine("  m-off ")
	if !strings.Contains(offLine, "offline") || !strings.Contains(offLine, "agents=claude") {
		t.Errorf("offline machine line unexpected:\n%s", offLine)
	}
	if strings.Contains(offLine, "load=") || strings.Contains(offLine, "avail=") {
		t.Errorf("offline machine line should not show live load/avail:\n%s", offLine)
	}

	wkLocalLine := findLine("  wk-local ")
	if !strings.Contains(wkLocalLine, "@hub") {
		t.Errorf("wk-local line missing @hub:\n%s", wkLocalLine)
	}
	wkRemoteLine := findLine("  wk-remote ")
	if !strings.Contains(wkRemoteLine, "@dev2") {
		t.Errorf("wk-remote line missing @dev2:\n%s", wkRemoteLine)
	}
}

func TestAutoMachineSelectionCriticalSkipAndConcurrentSpread(t *testing.T) {
	t.Run("settings_accepts_auto_and_machineByName_normalizes_auto", func(t *testing.T) {
		s, sp, _ := newMemoryTestServer(t)
		h := s.Routes()

		if got := s.machineByName("AUTO"); got != "auto" {
			t.Fatalf("machineByName(AUTO) = %q, want auto", got)
		}
		if got := s.resolveDirMachine("auto"); got != "" {
			t.Fatalf("resolveDirMachine(auto) = %q, want empty (hub)", got)
		}

		req := httptest.NewRequest(http.MethodPatch, "/api/super/settings", strings.NewReader(`{"worker_machine":"AUTO","worker_cwd":"~/agent-workspace"}`))
		req.Header.Set("Authorization", "Bearer "+s.token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("PATCH worker_machine=AUTO status=%d body=%s", rec.Code, rec.Body.String())
		}
		if st := sp.settings(); st.WorkerMachine != "auto" || st.WorkerCwd != "~/agent-workspace" {
			t.Fatalf("settings after PATCH auto = machine=%q cwd=%q, want auto / ~/agent-workspace", st.WorkerMachine, st.WorkerCwd)
		}
	})

	t.Run("formula_candidate_filtering_and_mem_guard_critical_skip", func(t *testing.T) {
		stubLocalAgentList(t, []string{"claude", "codex"})
		sp, _, _ := newPendingTestEnv(t)
		now := time.Now()
		sp.nowFn = func() time.Time { return now }

		h := newHerdr("", "hub-host", sp.dir)
		h.attach(&Machine{ID: "dev-busy", Name: "dev-busy", Home: "/home/a", Agents: []string{"codex"}, Online: true})
		h.attach(&Machine{ID: "dev-big", Name: "dev-big", Home: "/home/b", Agents: []string{"codex"}, Online: true})
		h.attach(&Machine{ID: "dev-crit", Name: "dev-crit", Home: "/home/c", Agents: []string{"codex"}, Online: true})
		h.attach(&Machine{ID: "dev-nocodex", Name: "dev-nocodex", Home: "/home/d", Agents: []string{"claude"}, Online: true})
		h.attach(&Machine{ID: "dev-empty", Name: "dev-empty", Home: "/home/e", Agents: []string{}, Online: true})
		h.attach(&Machine{ID: "dev-off", Name: "dev-off", Home: "/home/f", Agents: []string{"codex"}, Online: false})
		sp.s.herdr = h

		// Seed metrics:
		// - hub:      8c, load=4.0, w=2 -> (2+4)/8 = 0.75
		// - dev-busy: 8c, load=3.0, w=1 -> (1+3)/8 = 0.50
		// - dev-big:  16c, load=4.0, w=0 -> (0+4)/16 = 0.25 (WINNER!)
		// - dev-crit: 32c, load=0.0, w=0 -> score 0.0 BUT mem_guard Critical (MUST SKIP!)
		// - dev-nocodex / dev-empty: missing codex (MUST SKIP!)
		// - dev-off: offline (MUST SKIP!)
		sp.memGuard.mu.Lock()
		sp.memGuard.entryLocked("").recordSample(HostMemorySample{TotalBytes: 32 * herdrGiB, AvailableBytes: 16 * herdrGiB, EffectiveCPUs: 8, Load1: 4.0, Load1Sampled: true}, now, "")
		sp.memGuard.entryLocked("dev-busy").recordSample(HostMemorySample{TotalBytes: 32 * herdrGiB, AvailableBytes: 16 * herdrGiB, EffectiveCPUs: 8, Load1: 3.0, Load1Sampled: true}, now, "")
		sp.memGuard.entryLocked("dev-big").recordSample(HostMemorySample{TotalBytes: 64 * herdrGiB, AvailableBytes: 40 * herdrGiB, EffectiveCPUs: 16, Load1: 4.0, Load1Sampled: true}, now, "")
		// Two consecutive critical samples trip memLevelCritical.
		critSample := HostMemorySample{TotalBytes: 64 * herdrGiB, AvailableBytes: 1 * herdrGiB, EffectiveCPUs: 32, Load1: 0.0, Load1Sampled: true}
		sp.memGuard.entryLocked("dev-crit").recordSample(critSample, now.Add(-15*time.Second), "")
		sp.memGuard.entryLocked("dev-crit").recordSample(critSample, now, "")
		sp.memGuard.mu.Unlock()

		sp.mu.Lock()
		sp.st.Workers["w1"] = &Worker{Name: "w1", Kind: "codex", Machine: "", Status: workerStatusWorking}
		sp.st.Workers["w2"] = &Worker{Name: "w2", Kind: "codex", Machine: "", Status: workerStatusWorking}
		sp.st.Workers["w3"] = &Worker{Name: "w3", Kind: "codex", Machine: "dev-busy", Status: workerStatusWorking}
		sp.mu.Unlock()

		picked, release, err := sp.selectAutoMachine("codex")
		if err != nil {
			t.Fatalf("selectAutoMachine(codex) err = %v", err)
		}
		release()
		if picked != "dev-big" {
			t.Fatalf("selectAutoMachine(codex) = %q, want dev-big", picked)
		}

		// Legacy node with Agents == nil is NOT falsely rejected.
		h.attach(&Machine{ID: "dev-legacy", Name: "dev-legacy", Home: "/home/l", Agents: nil, Online: true})
		sp.memGuard.mu.Lock()
		sp.memGuard.entryLocked("dev-legacy").recordSample(HostMemorySample{TotalBytes: 32 * herdrGiB, AvailableBytes: 24 * herdrGiB, EffectiveCPUs: 8, Load1: 0.0, Load1Sampled: true}, now, "")
		sp.memGuard.mu.Unlock()
		pickedLegacy, releaseLegacy, err := sp.selectAutoMachine("codex")
		if err != nil {
			t.Fatalf("selectAutoMachine(legacy) err = %v", err)
		}
		releaseLegacy()
		if pickedLegacy != "dev-legacy" {
			t.Fatalf("selectAutoMachine with idle legacy node = %q, want dev-legacy", pickedLegacy)
		}

		// When all codex-capable machines are critical or missing kind, return a clear error.
		stubLocalAgentList(t, []string{"claude"}) // remove codex from hub
		h.detach("dev-busy", nil)
		h.detach("dev-big", nil)
		h.detach("dev-legacy", nil)
		_, _, err = sp.selectAutoMachine("codex")
		if err == nil {
			t.Fatal("expected error when no eligible machine exists, got nil")
		}
		if !strings.Contains(err.Error(), "memory-critical") || !strings.Contains(err.Error(), "missing codex") {
			t.Fatalf("error should explain critical & missing-kind reasons, got: %v", err)
		}
	})

	t.Run("concurrent_burst_10_auto_spawns_spreads_evenly_across_idle_nodes", func(t *testing.T) {
		stubLocalAgentList(t, []string{"codex"})

		srv, sp, _, call := newSpawnCwdTestEnv(t, func(_, _ string) (string, string, *HerdrError) {
			return "hw1", "hw1:p1", nil
		})
		now := time.Now()
		sp.nowFn = func() time.Time { return now }

		// Attach 2 idle remote nodes (dev2, dev3) alongside idle hub (3 x 8c total).
		// Delay /api/node/ensure-dir slightly so concurrent spawns overlap in-flight
		// BEFORE sp.st.Workers is populated!
		for _, id := range []string{"dev2", "dev3"} {
			remoteHome := t.TempDir()
			remoteSock := filepath.Join(remoteHome, "herdr.sock")
			var seq int
			var seqMu sync.Mutex
			startFakeHerdrSocket(t, remoteSock, func(method string, params map[string]any) (any, *HerdrError, bool) {
				if method == "workspace.create" {
					seqMu.Lock()
					seq++
					n := seq
					seqMu.Unlock()
					wsID := fmt.Sprintf("rw-%s-%d", id, n)
					return map[string]any{
						"workspace": map[string]any{"workspace_id": wsID},
						"root_pane": map[string]any{"pane_id": wsID + ":p1"},
					}, nil, false
				}
				return map[string]any{}, nil, false
			})
			nodeSrv := &Server{herdr: newHerdr(remoteSock, id, remoteHome), home: remoteHome, node: true}
			baseMux := nodeSrv.NodeRoutes()
			slowMux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/node/ensure-dir" {
					time.Sleep(40 * time.Millisecond)
				}
				baseMux.ServeHTTP(w, r)
			})
			nodeTS := httptest.NewServer(slowMux)
			t.Cleanup(nodeTS.Close)

			srv.herdr.attach(&Machine{
				ID:     id,
				Name:   id,
				Home:   remoteHome,
				Agents: []string{"codex"},
				Online: true,
				conn:   &herdrConn{dial: unixDialer(remoteSock)},
				client: rewriteHostClient(nodeTS),
			})
		}

		sp.memGuard.mu.Lock()
		for _, id := range []string{"", "dev2", "dev3"} {
			sp.memGuard.entryLocked(id).recordSample(HostMemorySample{
				TotalBytes: 32 * herdrGiB, AvailableBytes: 24 * herdrGiB,
				EffectiveCPUs: 8, Load1: 0.0, Load1Sampled: true,
			}, now, "")
		}
		sp.memGuard.mu.Unlock()

		// Also configure default WorkerMachine = "auto" and mix explicit & omitted machine.
		sp.mu.Lock()
		sp.st.Settings.WorkerMachine = "auto"
		sp.st.Settings.WorkerCwd = "~"
		sp.mu.Unlock()

		const totalSpawns = 10
		startCh := make(chan struct{})
		var wg sync.WaitGroup
		var resMu sync.Mutex
		counts := map[string]int{}
		var errs []string

		for i := range totalSpawns {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-startCh
				payload := map[string]any{
					"name": fmt.Sprintf("burst-%d", idx),
					"task": fmt.Sprintf("parallel task %d", idx),
				}
				if idx%2 == 0 {
					payload["machine"] = "auto"
				}
				rec := call(http.MethodPost, "/api/super/spawn", payload)
				if rec.Code != http.StatusAccepted {
					resMu.Lock()
					errs = append(errs, fmt.Sprintf("spawn %d status=%d body=%s", idx, rec.Code, rec.Body.String()))
					resMu.Unlock()
					return
				}
				var resp map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
					resMu.Lock()
					errs = append(errs, err.Error())
					resMu.Unlock()
					return
				}
				picked, _ := resp["machine"].(string)
				resMu.Lock()
				counts[picked]++
				resMu.Unlock()
			}(i)
		}
		close(startCh)
		wg.Wait()

		if len(errs) > 0 {
			t.Fatalf("concurrent auto spawns failed:\n%s", strings.Join(errs, "\n"))
		}
		if len(counts) != 3 {
			t.Fatalf("expected all 3 machines (hub, dev2, dev3) to receive work, got counts=%v", counts)
		}
		for _, m := range []string{"hub", "dev2", "dev3"} {
			if counts[m] < 3 || counts[m] > 4 {
				t.Fatalf("uneven spread across 3 idle 8c nodes for 10 concurrent spawns: %v", counts)
			}
		}
		// After all spawns complete, in-flight reservations must be cleanly drained to 0.
		sp.mu.Lock()
		leftover := len(sp.autoInFlight)
		sp.mu.Unlock()
		if leftover != 0 {
			t.Fatalf("expected autoInFlight to drain to 0, got %d entries", leftover)
		}

		// Synchronous spawn error (duplicate worker name) must also release autoInFlight cleanly.
		recDup := call(http.MethodPost, "/api/super/spawn", map[string]any{
			"name":    "burst-0",
			"machine": "auto",
			"task":    "duplicate name should fail cleanly without leaking autoInFlight",
		})
		if recDup.Code != http.StatusBadRequest {
			t.Fatalf("duplicate auto spawn status=%d, want 400: %s", recDup.Code, recDup.Body.String())
		}
		sp.mu.Lock()
		leftoverAfterErr := len(sp.autoInFlight)
		sp.mu.Unlock()
		if leftoverAfterErr != 0 {
			t.Fatalf("expected autoInFlight to stay 0 after sync error, got %d entries", leftoverAfterErr)
		}
	})
}

func TestCrossMachineDefaultCwdAndCreatedEmptyFlag(t *testing.T) {
	t.Run("resolveDefaultWorkerCwd_matrix", func(t *testing.T) {
		hub := &Machine{ID: "", Name: "hub", Home: "/home/alice", Local: true}
		dev2 := &Machine{ID: "dev2", Name: "dev2", Home: "/home/bob", Local: false}

		// Same machine preserves absolute path outside home.
		if got := resolveDefaultWorkerCwd(hub, "", "/opt/shared/repo", "", "/home/alice", "/var/home/alice"); got != "/opt/shared/repo" {
			t.Errorf("same-machine outside-home = %q, want /opt/shared/repo", got)
		}
		// Different machine maps Hub home path -> ~/...
		if got := resolveDefaultWorkerCwd(dev2, "", "/home/alice/agent-workspace", "", "/home/alice", "/var/home/alice"); got != "~/agent-workspace" {
			t.Errorf("hub home path on dev2 = %q, want ~/agent-workspace", got)
		}
		// Symlink realHome also maps -> ~/...
		if got := resolveDefaultWorkerCwd(dev2, "", "/var/home/alice/agent-workspace/sub", "", "/home/alice", "/var/home/alice"); got != "~/agent-workspace/sub" {
			t.Errorf("hub realHome path on dev2 = %q, want ~/agent-workspace/sub", got)
		}
		// Already ~/... stays ~/...
		if got := resolveDefaultWorkerCwd(dev2, "", "~/agent-workspace", "", "/home/alice", ""); got != "~/agent-workspace" {
			t.Errorf("tilde path on dev2 = %q, want ~/agent-workspace", got)
		}
		// Outside-home path on different machine falls back safely to "" (m.Home).
		if got := resolveDefaultWorkerCwd(dev2, "", "/opt/hub-only/repo", "", "/home/alice", ""); got != "" {
			t.Errorf("outside-home path on dev2 = %q, want empty fallback", got)
		}
		// Path traversal ~/../etc rejected safely.
		if got := resolveDefaultWorkerCwd(dev2, "", "~/../etc", "", "/home/alice", ""); got != "" {
			t.Errorf("traversal path on dev2 = %q, want empty fallback", got)
		}
		// WorkerMachine == "auto" aligns home-relative path consistently on both hub and remote.
		if got := resolveDefaultWorkerCwd(dev2, "auto", "/home/alice/agent-workspace", "", "/home/alice", ""); got != "~/agent-workspace" {
			t.Errorf("auto mode home path on dev2 = %q, want ~/agent-workspace", got)
		}
		if got := resolveDefaultWorkerCwd(hub, "auto", "/home/alice/agent-workspace", "", "/home/alice", ""); got != "~/agent-workspace" {
			t.Errorf("auto mode home path on hub = %q, want ~/agent-workspace", got)
		}
	})

	t.Run("remote_spawn_aligns_default_cwd_and_reports_cwd_created_empty", func(t *testing.T) {
		stubLocalAgentList(t, []string{"codex"})

		remoteHome := t.TempDir()
		remoteSock := filepath.Join(remoteHome, "dev2-herdr.sock")
		var mu sync.Mutex
		var remoteCwds []string
		seq := 0
		startFakeHerdrSocket(t, remoteSock, func(method string, params map[string]any) (any, *HerdrError, bool) {
			if method == "workspace.create" {
				cwd, _ := params["cwd"].(string)
				mu.Lock()
				remoteCwds = append(remoteCwds, cwd)
				seq++
				n := seq
				mu.Unlock()
				return map[string]any{
					"workspace": map[string]any{"workspace_id": fmt.Sprintf("rw%d", n)},
					"root_pane": map[string]any{"pane_id": fmt.Sprintf("rw%d:p1", n)},
				}, nil, false
			}
			return map[string]any{}, nil, false
		})

		nodeSrv := &Server{herdr: newHerdr(remoteSock, "dev2", remoteHome), home: remoteHome, node: true}
		nodeTS := httptest.NewServer(nodeSrv.NodeRoutes())
		defer nodeTS.Close()

		srv, sp, hubHome, call := newSpawnCwdTestEnv(t, func(_, _ string) (string, string, *HerdrError) {
			return "hw1", "hw1:p1", nil
		})
		srv.herdr.attach(&Machine{
			ID:     "dev2",
			Name:   "dev2",
			Home:   remoteHome,
			Agents: []string{"codex"},
			Online: true,
			conn:   &herdrConn{dial: unixDialer(remoteSock)},
			client: rewriteHostClient(nodeTS),
		})

		// Default machine is Hub (""), default WorkerCwd is <hubHome>/agent-workspace.
		sp.mu.Lock()
		sp.st.Settings.WorkerMachine = ""
		sp.st.Settings.WorkerCwd = filepath.Join(hubHome, "agent-workspace")
		sp.mu.Unlock()

		// 1) First spawn on dev2 omitting --cwd -> maps to <remoteHome>/agent-workspace,
		// creates missing dir on dev2, and returns cwd_created_empty: true + machine: "dev2".
		wantRemoteDir := filepath.Join(remoteHome, "agent-workspace")
		rec1 := call(http.MethodPost, "/api/super/spawn", map[string]any{
			"name":    "align-first",
			"machine": "dev2",
			"task":    "first spawn on dev2 without explicit cwd",
		})
		if rec1.Code != http.StatusAccepted {
			t.Fatalf("first remote spawn = %d: %s", rec1.Code, rec1.Body.String())
		}
		var resp1 map[string]any
		if err := json.Unmarshal(rec1.Body.Bytes(), &resp1); err != nil {
			t.Fatal(err)
		}
		if resp1["machine"] != "dev2" {
			t.Fatalf("resp1 machine = %v, want dev2", resp1["machine"])
		}
		if resp1["cwd"] != wantRemoteDir {
			t.Fatalf("resp1 cwd = %v, want %q", resp1["cwd"], wantRemoteDir)
		}
		if resp1["cwd_created_empty"] != true {
			t.Fatalf("resp1 cwd_created_empty = %v, want true (full resp: %v)", resp1["cwd_created_empty"], resp1)
		}
		if !isDir(wantRemoteDir) {
			t.Fatalf("expected %s to exist on dev2", wantRemoteDir)
		}

		// 2) Second spawn on dev2 omitting --cwd -> dir ALREADY exists, so cwd_created_empty is OMITTED!
		rec2 := call(http.MethodPost, "/api/super/spawn", map[string]any{
			"name":    "align-second",
			"machine": "dev2",
			"task":    "second spawn on dev2 when dir already exists",
		})
		if rec2.Code != http.StatusAccepted {
			t.Fatalf("second remote spawn = %d: %s", rec2.Code, rec2.Body.String())
		}
		var resp2 map[string]any
		if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
			t.Fatal(err)
		}
		if resp2["cwd"] != wantRemoteDir {
			t.Fatalf("resp2 cwd = %v, want %q", resp2["cwd"], wantRemoteDir)
		}
		if _, present := resp2["cwd_created_empty"]; present {
			t.Fatalf("resp2 must omit cwd_created_empty when dir already existed: %v", resp2)
		}

		// 3) Hub default WorkerCwd outside home -> remote spawn omitting --cwd falls back safely to remoteHome (~)
		// and omits cwd_created_empty.
		outsideDir := t.TempDir()
		sp.mu.Lock()
		sp.st.Settings.WorkerCwd = outsideDir
		sp.mu.Unlock()
		rec3 := call(http.MethodPost, "/api/super/spawn", map[string]any{
			"name":    "outside-fallback",
			"machine": "dev2",
			"task":    "spawn on dev2 when default cwd is outside hub home",
		})
		if rec3.Code != http.StatusAccepted {
			t.Fatalf("outside fallback spawn = %d: %s", rec3.Code, rec3.Body.String())
		}
		var resp3 map[string]any
		if err := json.Unmarshal(rec3.Body.Bytes(), &resp3); err != nil {
			t.Fatal(err)
		}
		if resp3["cwd"] != remoteHome {
			t.Fatalf("resp3 cwd = %v, want remoteHome %q", resp3["cwd"], remoteHome)
		}
		if _, present := resp3["cwd_created_empty"]; present {
			t.Fatalf("resp3 must omit cwd_created_empty for ~: %v", resp3)
		}

		// 4) Local Hub spawn creating a missing dir echoes machine:"hub" and does NOT set cwd_created_empty.
		localFresh := filepath.Join(hubHome, "local-new-dir")
		rec4 := call(http.MethodPost, "/api/super/spawn", map[string]any{
			"name":    "local-fresh",
			"machine": "hub",
			"cwd":     localFresh,
			"task":    "local hub spawn in new dir",
		})
		if rec4.Code != http.StatusAccepted {
			t.Fatalf("local fresh spawn = %d: %s", rec4.Code, rec4.Body.String())
		}
		var resp4 map[string]any
		if err := json.Unmarshal(rec4.Body.Bytes(), &resp4); err != nil {
			t.Fatal(err)
		}
		if resp4["machine"] != "hub" {
			t.Fatalf("resp4 machine = %v, want hub", resp4["machine"])
		}
		if _, present := resp4["cwd_created_empty"]; present {
			t.Fatalf("local hub spawn must omit cwd_created_empty: %v", resp4)
		}
	})
}
