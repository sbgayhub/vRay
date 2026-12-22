package core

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
	"testing"
	"time"

	xlog "github.com/xtls/xray-core/common/log"
	xray "github.com/xtls/xray-core/core"

	"github.com/sbgayhub/vray/internal/core/configgen"
)

func localInspectionNode(t *testing.T, handler http.Handler) configgen.Outbound {
	t.Helper()
	api := httptest.NewServer(handler)
	t.Cleanup(api.Close)
	apiURL, _ := url.Parse(api.URL)
	port := freePort(t)
	configuration, _ := json.Marshal(map[string]any{
		"log": map[string]any{"loglevel": "none"},
		"inbounds": []any{map[string]any{
			"listen": "127.0.0.1", "port": port, "protocol": "shadowsocks",
			"settings": map[string]any{"method": "aes-128-gcm", "password": "inspection-test-password", "network": "tcp"},
		}},
		"outbounds": []any{map[string]any{
			"protocol": "freedom", "settings": map[string]any{
				"redirect": apiURL.Host, "finalRules": []any{map[string]any{"action": "allow", "ip": []string{"127.0.0.1/32"}}},
			},
		}},
	})
	server, err := xray.StartInstance("json", configuration)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return configgen.Outbound{Protocol: "shadowsocks", Address: "127.0.0.1", Port: port, Method: "aes-128-gcm", Secret: "inspection-test-password"}
}

type inspectionLogSpy struct{ markers atomic.Int32 }

func (s *inspectionLogSpy) Handle(message xlog.Message) {
	if strings.Contains(message.String(), "inspection-log-check") {
		s.markers.Add(1)
	}
}

func TestNodeHTTPClientUsesRealSelectedProxyAndPreservesEngine(t *testing.T) {
	// 该目标地址没有本地 DNS 记录。只有上面的真实 Shadowsocks 服务器
	// 才能通过重定向远端目标访问测试 API。
	const destination = "http://exit-probe.invalid/metadata"
	for _, connected := range []bool{false, true} {
		name := "idle"
		if connected {
			name = "connected-with-blocking-user-rules"
		}
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			node := localInspectionNode(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				_, _ = io.WriteString(w, `{"ip":"8.8.4.4"}`)
			}))
			e := New()
			defer e.Stop()
			if connected {
				if err := e.Start([]byte(`{"log":{"loglevel":"none"},"outbounds":[{"tag":"blocked","protocol":"blackhole"}],"routing":{"rules":[{"type":"field","network":"tcp","outboundTag":"blocked"}]}}`)); err != nil {
					t.Fatal(err)
				}
			}
			originalInstance := e.inst
			spy := &inspectionLogSpy{}
			xlog.RegisterHandler(spy)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			client, cleanup, err := e.NodeHTTPClient(ctx, node)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			if client.Transport.(*http.Transport).Proxy != nil {
				t.Fatal("inspection client consults environment proxy")
			}
			response, err := client.Get(destination)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := io.ReadAll(response.Body)
			response.Body.Close()
			if err != nil || string(raw) != `{"ip":"8.8.4.4"}` || requests.Load() != 1 {
				t.Fatalf("proxy request: body=%q requests=%d error=%v", raw, requests.Load(), err)
			}
			cleanup()
			if e.inst != originalInstance || e.Running() != connected {
				t.Fatal("inspection changed the main engine or its running state")
			}
			if connected {
				manager := e.inst.Outbound
				if manager.GetDefaultHandler().Tag() != "blocked" || len(manager.ListHandlers(context.Background())) != 1 {
					t.Fatal("inspection replaced the default route or left an outbound behind")
				}
			}
			xlog.Record(&xlog.GeneralMessage{Content: "inspection-log-check"})
			if spy.markers.Load() != 1 {
				t.Fatal("inspection replaced the process log handler")
			}
		})
	}
}

func TestNodeHTTPClientCancellationClosesProxyRequest(t *testing.T) {
	arrived, cancelled := make(chan struct{}), make(chan struct{})
	node := localInspectionNode(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(arrived)
		<-r.Context().Done()
		close(cancelled)
	}))
	e := New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client, cleanup, err := e.NodeHTTPClient(ctx, node)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	done := make(chan error, 1)
	go func() {
		response, err := client.Get("http://exit-probe.invalid/wait")
		if response != nil {
			response.Body.Close()
		}
		done <- err
	}()
	select {
	case <-arrived:
	case <-time.After(3 * time.Second):
		t.Fatal("request never reached the selected proxy's API")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled request succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not interrupt the HTTP connection")
	}
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not release the remote proxy request")
	}
}

type inspectionStubConn struct {
	readData string
	readErr  error
	writeN   int
	writeErr error
}

func (c *inspectionStubConn) Read(p []byte) (int, error) {
	return copy(p, c.readData), c.readErr
}

func (c *inspectionStubConn) Write([]byte) (int, error) { return c.writeN, c.writeErr }
func (c *inspectionStubConn) Close() error              { return nil }
func (c *inspectionStubConn) LocalAddr() net.Addr       { return nil }
func (c *inspectionStubConn) RemoteAddr() net.Addr      { return nil }
func (c *inspectionStubConn) SetDeadline(time.Time) error {
	return nil
}
func (c *inspectionStubConn) SetReadDeadline(time.Time) error  { return nil }
func (c *inspectionStubConn) SetWriteDeadline(time.Time) error { return nil }

func TestInspectionConnectionReplacesAmbiguousIOWithTrackedCause(t *testing.T) {
	kernelErr := errors.New("failed to process outbound traffic > failed to find an available destination > auth failed code 404")
	tracked := func() *inspectionErrorTracker {
		tracker := &inspectionErrorTracker{}
		tracker.SubmitError(kernelErr)
		return tracker
	}
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	deadlineCtx, deadlineCancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer deadlineCancel()
	tlsErr := errors.New("tls: failed to verify certificate")

	cases := []struct {
		name      string
		write     bool
		readData  string
		ioErr     error
		writeN    int
		tracker   *inspectionErrorTracker
		ctx       context.Context
		wantCause bool
		wantIs    error
		wantN     int
	}{
		{name: "tracked closed pipe read", readData: "data", ioErr: io.ErrClosedPipe, tracker: tracked(), ctx: context.Background(), wantCause: true, wantN: 4},
		{name: "tracked eof read", ioErr: io.EOF, tracker: tracked(), ctx: context.Background(), wantCause: true},
		{name: "tracked unexpected eof read", ioErr: io.ErrUnexpectedEOF, tracker: tracked(), ctx: context.Background(), wantCause: true},
		{name: "tracked closed pipe write", write: true, writeN: 4, ioErr: io.ErrClosedPipe, tracker: tracked(), ctx: context.Background(), wantCause: true, wantN: 4},
		{name: "no tracker preserves closed pipe", ioErr: io.ErrClosedPipe, ctx: context.Background(), wantIs: io.ErrClosedPipe},
		{name: "no tracker preserves eof", ioErr: io.EOF, ctx: context.Background(), wantIs: io.EOF},
		{name: "empty tracker preserves eof", ioErr: io.EOF, tracker: &inspectionErrorTracker{}, ctx: context.Background(), wantIs: io.EOF},
		{name: "own cancellation preserves closed pipe", ioErr: io.ErrClosedPipe, tracker: tracked(), ctx: canceledCtx, wantIs: io.ErrClosedPipe},
		{name: "own deadline preserves eof", ioErr: io.EOF, tracker: tracked(), ctx: deadlineCtx, wantIs: io.EOF},
		{name: "non ambiguous tls error unchanged", ioErr: tlsErr, tracker: tracked(), ctx: context.Background(), wantIs: tlsErr},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &inspectionStubConn{readData: tc.readData, readErr: tc.ioErr, writeN: tc.writeN, writeErr: tc.ioErr}
			conn := &inspectionConnection{Conn: stub, ctx: tc.ctx, tracker: tc.tracker}
			var n int
			var err error
			if tc.write {
				n, err = conn.Write(make([]byte, 16))
			} else {
				n, err = conn.Read(make([]byte, 16))
			}
			if n != tc.wantN {
				t.Fatalf("n = %d, want %d", n, tc.wantN)
			}
			if tc.wantCause {
				if err == nil || !strings.Contains(err.Error(), "auth failed code 404") {
					t.Fatalf("error = %v, want tracked kernel cause", err)
				}
				if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) {
					t.Fatalf("error still ambiguous: %v", err)
				}
				return
			}
			if !errors.Is(err, tc.wantIs) {
				t.Fatalf("error = %v, want %v", err, tc.wantIs)
			}
		})
	}
}

func TestInspectionTrackerRedactsKnownNodeCredentials(t *testing.T) {
	const (
		first  = "alpha-test-value"
		second = "bravo-test-value"
		third  = "charlie-test-value"
		fourth = "delta-test-value"
		fifth  = "echo-test-value"
	)
	node := configgen.Outbound{
		Secret:         first,
		FinalMaskParam: second,
		PreSharedKey:   third,
		Headers: map[string]string{
			"Authorization": fourth,
			"X-Api-Key":     fifth,
			"User-Agent":    "normal-agent",
		},
	}
	tracker := newInspectionErrorTracker(node)
	tracker.SubmitError(errors.New("failed to process outbound traffic > auth failed for " + first +
		"; mask=" + second + "; psk=" + third + "; Authorization: " + fourth + "; key=" + fifth))
	tracker.SubmitError(errors.New("later error must not replace the first"))
	cause := tracker.Err()
	if cause == nil || !strings.Contains(cause.Error(), "auth failed") {
		t.Fatalf("cause = %v, want first auth failure", cause)
	}
	for _, leaked := range []string{first, second, third, fourth, fifth, "later error"} {
		if strings.Contains(cause.Error(), leaked) {
			t.Fatalf("error leaked %q: %s", leaked, cause.Error())
		}
	}

	shortTracker := newInspectionErrorTracker(configgen.Outbound{Secret: "cp"})
	shortTracker.SubmitError(errors.New("dial tcp failed; auth secret cp"))
	shortCause := shortTracker.Err()
	if shortCause == nil || strings.Contains(shortCause.Error(), "secret cp") {
		t.Fatalf("short secret was not redacted: %v", shortCause)
	}
	if !strings.Contains(shortCause.Error(), "tcp") {
		t.Fatalf("word containing short secret was over-redacted: %v", shortCause)
	}
}
