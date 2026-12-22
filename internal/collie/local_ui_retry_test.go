package collie

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

type stubRoundTripperFunc func(*http.Request) (*http.Response, error)

func (f stubRoundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func reserveClosedLoopbackAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen loopback: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func TestLocalUIProxyDialRetryAbsorbsHubRestart(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "GET_super", method: http.MethodGet, path: "/api/super"},
		{name: "HEAD_file", method: http.MethodHead, path: "/api/file?path=/tmp/demo.jpg"},
		{name: "POST_say_before_connect", method: http.MethodPost, path: "/api/super/say", body: `{"text":"hi"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			addr := reserveClosedLoopbackAddr(t)
			hubURL := "http://" + addr
			target, err := url.Parse(hubURL)
			if err != nil {
				t.Fatal(err)
			}

			proxy := newLocalUIProxy(hubURL, "machine-tok", "", target)
			fastRT := newLocalUIRetryTransport([]time.Duration{
				15 * time.Millisecond,
				30 * time.Millisecond,
				60 * time.Millisecond,
				100 * time.Millisecond,
				150 * time.Millisecond,
			})
			proxy.proxy.Transport = fastRT
			proxy.client.Transport = fastRT

			started := make(chan struct{})
			srvErr := make(chan error, 1)
			var srv *http.Server
			go func() {
				time.Sleep(45 * time.Millisecond)
				ln, lErr := net.Listen("tcp", addr)
				if lErr != nil {
					srvErr <- lErr
					return
				}
				srv = &http.Server{
					Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.Method == http.MethodPost {
							raw, _ := io.ReadAll(r.Body)
							if string(raw) != tc.body {
								w.WriteHeader(http.StatusBadRequest)
								return
							}
						}
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(http.StatusOK)
						if r.Method != http.MethodHead {
							_, _ = w.Write([]byte(`{"ok":true,"from":"restarted-hub"}`))
						}
					}),
				}
				close(started)
				_ = srv.Serve(ln)
			}()
			t.Cleanup(func() {
				select {
				case <-started:
					if srv != nil {
						ctx, cancel := context.WithTimeout(context.Background(), time.Second)
						defer cancel()
						_ = srv.Shutdown(ctx)
					}
				default:
				}
			})

			var bodyReader io.Reader
			if tc.body != "" {
				bodyReader = strings.NewReader(tc.body)
			}
			req := httptest.NewRequest(tc.method, tc.path, bodyReader)
			rec := httptest.NewRecorder()
			proxy.ServeHTTP(rec, req)

			select {
			case lErr := <-srvErr:
				t.Skipf("loopback port %s was reclaimed before simulated restart: %v", addr, lErr)
			default:
			}

			if rec.Code != http.StatusOK {
				t.Fatalf("%s %s = %d %q, want 200 after restart recovery", tc.method, tc.path, rec.Code, rec.Body.String())
			}
			if tc.method != http.MethodHead && !strings.Contains(rec.Body.String(), `"restarted-hub"`) {
				t.Fatalf("unexpected body: %q", rec.Body.String())
			}
		})
	}
}

func TestLocalUIProxyTransientDropRetriesIdempotentMethodsOnly(t *testing.T) {
	t.Parallel()

	target, _ := url.Parse("http://127.0.0.1:17799")
	proxy := newLocalUIProxy(target.String(), "machine-tok", "", target)

	var getAttempts atomic.Int32
	proxy.proxy.Transport = &localUIRetryTransport{
		delays: []time.Duration{5 * time.Millisecond, 10 * time.Millisecond, 20 * time.Millisecond},
		sleep:  func(context.Context, time.Duration) error { return nil },
		base: stubRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			n := getAttempts.Add(1)
			switch n {
			case 1:
				return nil, io.EOF
			case 2:
				return nil, syscall.ECONNRESET
			default:
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
					Request:    req,
				}, nil
			}
		}),
	}

	recGet := httptest.NewRecorder()
	proxy.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/api/file?path=/tmp/a.jpg", nil))
	if recGet.Code != http.StatusOK || getAttempts.Load() != 3 {
		t.Fatalf("GET transient drop: status=%d attempts=%d body=%q, want 200 after 3 attempts", recGet.Code, getAttempts.Load(), recGet.Body.String())
	}

	var headAttempts atomic.Int32
	proxy.proxy.Transport = &localUIRetryTransport{
		delays: []time.Duration{5 * time.Millisecond, 10 * time.Millisecond},
		sleep:  func(context.Context, time.Duration) error { return nil },
		base: stubRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			if headAttempts.Add(1) == 1 {
				return nil, io.EOF
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{},
				Body:       http.NoBody,
				Request:    req,
			}, nil
		}),
	}
	recHead := httptest.NewRecorder()
	proxy.ServeHTTP(recHead, httptest.NewRequest(http.MethodHead, "/api/file?path=/tmp/a.jpg", nil))
	if recHead.Code != http.StatusOK || headAttempts.Load() != 2 {
		t.Fatalf("HEAD transient drop: status=%d attempts=%d, want 200 after 2 attempts", recHead.Code, headAttempts.Load())
	}

	// A POST that fails after dial (mid-request EOF) must NOT be retried at RoundTrip layer.
	var postAttempts atomic.Int32
	proxy.proxy.Transport = &localUIRetryTransport{
		delays: []time.Duration{5 * time.Millisecond, 10 * time.Millisecond},
		sleep:  func(context.Context, time.Duration) error { return nil },
		base: stubRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
			postAttempts.Add(1)
			return nil, io.EOF
		}),
	}
	recPost := httptest.NewRecorder()
	proxy.ServeHTTP(recPost, httptest.NewRequest(http.MethodPost, "/api/super/say", strings.NewReader(`{"text":"once"}`)))
	if recPost.Code != http.StatusBadGateway || postAttempts.Load() != 1 {
		t.Fatalf("POST mid-flight EOF: status=%d attempts=%d body=%q, want 502 with 1 attempt", recPost.Code, postAttempts.Load(), recPost.Body.String())
	}
}

func TestLocalUIProxySanitizesUnreachableErrorsAndHonorsCancel(t *testing.T) {
	t.Parallel()

	addr := reserveClosedLoopbackAddr(t)
	hubURL := "http://" + addr
	target, err := url.Parse(hubURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := newLocalUIProxy(hubURL, "machine-tok", "", target)
	shortRT := newLocalUIRetryTransport([]time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 30 * time.Millisecond})
	proxy.proxy.Transport = shortRT
	proxy.client.Transport = shortRT

	// 1) /api/* returns structured 502 JSON without raw dial tcp / IP / connection refused.
	start := time.Now()
	recAPI := httptest.NewRecorder()
	proxy.ServeHTTP(recAPI, httptest.NewRequest(http.MethodGet, "/api/super", nil))
	elapsed := time.Since(start)
	if recAPI.Code != http.StatusBadGateway {
		t.Fatalf("/api/super status = %d, want 502", recAPI.Code)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("retry budget blew up: elapsed=%v", elapsed)
	}
	var payload map[string]string
	if err := json.Unmarshal(recAPI.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode 502 JSON: %v (raw=%q)", err, recAPI.Body.String())
	}
	if payload["code"] != "hub_unreachable" {
		t.Fatalf("502 code = %q, want hub_unreachable", payload["code"])
	}
	if payload["error"] != "暂时连不上 Hub，正在等待恢复…" {
		t.Fatalf("502 error = %q, want calm localized hub message", payload["error"])
	}
	rawAPI := strings.ToLower(recAPI.Body.String())
	for _, leak := range []string{"dial tcp", "connection refused", strings.ToLower(addr)} {
		if strings.Contains(rawAPI, leak) {
			t.Fatalf("/api/super 502 leaked %q: %s", leak, recAPI.Body.String())
		}
	}

	// 2) Non-/api/ path also avoids raw Go dial strings.
	recPage := httptest.NewRecorder()
	proxy.ServeHTTP(recPage, httptest.NewRequest(http.MethodGet, "/", nil))
	if recPage.Code != http.StatusBadGateway {
		t.Fatalf("/ status = %d, want 502", recPage.Code)
	}
	rawPage := strings.ToLower(recPage.Body.String())
	for _, leak := range []string{"dial tcp", "connection refused", strings.ToLower(addr)} {
		if strings.Contains(rawPage, leak) {
			t.Fatalf("/ 502 leaked %q: %s", leak, recPage.Body.String())
		}
	}

	// 3) /api/local-ui/restore returns sanitized 502 without X-Collie-Auth or dial tcp leak.
	reqRestore := httptest.NewRequest(http.MethodPost, "/api/local-ui/restore", nil)
	reqRestore.Host = "127.0.0.1:17788"
	recRestore := httptest.NewRecorder()
	proxy.ServeHTTP(recRestore, reqRestore)
	if recRestore.Code != http.StatusBadGateway {
		t.Fatalf("/api/local-ui/restore status = %d, want 502", recRestore.Code)
	}
	if got := recRestore.Header().Get("X-Collie-Auth"); got != "" {
		t.Fatalf("transient restore 502 must not emit X-Collie-Auth, got %q", got)
	}
	rawRestore := strings.ToLower(recRestore.Body.String())
	for _, leak := range []string{"dial tcp", "connection refused", strings.ToLower(addr)} {
		if strings.Contains(rawRestore, leak) {
			t.Fatalf("/api/local-ui/restore leaked %q: %s", leak, recRestore.Body.String())
		}
	}

	// 4) Default retry schedule stays strictly <= 3s.
	if budget := localUIRetryBudget(localUIRetryDelays); budget <= 0 || budget > 3*time.Second {
		t.Fatalf("localUIRetryBudget = %v, want (0, 3s]", budget)
	}

	// 5) Request context cancellation exits retry loop immediately.
	slowRT := newLocalUIRetryTransport([]time.Duration{5 * time.Second, 5 * time.Second})
	proxy.proxy.Transport = slowRT
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	cStart := time.Now()
	_, cErr := slowRT.RoundTrip(httptest.NewRequest(http.MethodGet, hubURL+"/api/super", nil).WithContext(ctx))
	if !errors.Is(cErr, context.DeadlineExceeded) && !errors.Is(cErr, context.Canceled) {
		t.Fatalf("canceled RoundTrip err = %v, want context cancellation", cErr)
	}
	if time.Since(cStart) > time.Second {
		t.Fatalf("canceled RoundTrip did not abort promptly: %v", time.Since(cStart))
	}
}
