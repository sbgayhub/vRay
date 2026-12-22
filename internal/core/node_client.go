package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	xlog "github.com/xtls/xray-core/app/log"
	"github.com/xtls/xray-core/app/outbound"
	proxyoutbound "github.com/xtls/xray-core/app/proxyman/outbound"
	xnet "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/common/session"
	"github.com/xtls/xray-core/core"

	"github.com/sbgayhub/vray/internal/core/configgen"
)

var inspectionSequence atomic.Uint64

// inspectionOutbound 在活动实例中没有流量计数器，只能通过其唯一的强制标签访问。
// 关闭操作与 Xray 自身的关闭流程共用，因此检查请求仍在进行时也可能发生关闭。
type inspectionOutbound struct {
	outbound.Handler
	tag  string
	once sync.Once
}

func (h *inspectionOutbound) Tag() string { return h.tag }
func (h *inspectionOutbound) Close() error {
	var err error
	h.once.Do(func() { err = h.Handler.Close() })
	return err
}

type inspectionErrorTracker struct {
	mu      sync.Mutex
	err     error
	secrets []string
}

func newInspectionErrorTracker(node configgen.Outbound) *inspectionErrorTracker {
	return &inspectionErrorTracker{secrets: inspectionSensitiveValues(node)}
}

func (t *inspectionErrorTracker) SubmitError(err error) {
	if t == nil || err == nil {
		return
	}
	detail := redactInspectionSecrets(err.Error(), t.secrets)
	if detail == "" {
		return
	}
	t.mu.Lock()
	if t.err == nil {
		t.err = errors.New(detail)
	}
	t.mu.Unlock()
}

func (t *inspectionErrorTracker) Err() error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.err
}

func inspectionSensitiveValues(node configgen.Outbound) []string {
	values := []string{node.Secret, node.FinalMaskParam, node.PreSharedKey}
	for key, value := range node.Headers {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "authorization", "proxy-authorization", "cookie", "set-cookie",
			"x-api-key", "x-auth-token", "api-key", "access-token", "token":
			values = append(values, value)
		}
	}
	sort.Slice(values, func(i, j int) bool { return len(values[i]) > len(values[j]) })
	return values
}

const inspectionRedacted = "[redacted]"

func redactInspectionSecrets(text string, secrets []string) string {
	for _, secret := range secrets {
		if secret != "" {
			text = replaceInspectionSecret(text, secret)
		}
	}
	return text
}

func replaceInspectionSecret(text, secret string) string {
	if len(secret) >= 3 {
		return strings.ReplaceAll(text, secret, inspectionRedacted)
	}
	var out strings.Builder
	for offset := 0; offset < len(text); {
		index := strings.Index(text[offset:], secret)
		if index < 0 {
			out.WriteString(text[offset:])
			break
		}
		index += offset
		end := index + len(secret)
		if (index == 0 || !isInspectionWordByte(text[index-1])) &&
			(end == len(text) || !isInspectionWordByte(text[end])) {
			out.WriteString(text[offset:index])
			out.WriteString(inspectionRedacted)
		} else {
			out.WriteString(text[offset:end])
		}
		offset = end
	}
	return out.String()
}

func isInspectionWordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// NodeHTTPClient 通过这个确切节点发送 HTTP 请求，不受当前路由规则和环境代理影响。
// 请求结束后必须运行 cleanup。
func (e *Engine) NodeHTTPClient(ctx context.Context, node configgen.Outbound) (client *http.Client, cleanup func(), err error) {
	return e.NodeHTTPClientWithSettings(ctx, node, configgen.Settings{}, true)
}

// NodeHTTPClientWithSettings 通过指定节点发送 HTTP 请求，并继承全局抗审查设置
// （uTLS 指纹、传输伪装头、TLS Fragment、ECH 等）。当 allowStdTLSProbe 为 false 时，
// 禁止使用 Go 标准库 crypto/tls 对跳过校验的节点执行证书取证探测。
func (e *Engine) NodeHTTPClientWithSettings(
	ctx context.Context,
	node configgen.Outbound,
	set configgen.Settings,
	allowStdTLSProbe bool,
) (client *http.Client, cleanup func(), err error) {
	var failureCleanup func()
	defer func() {
		if recover() != nil {
			if failureCleanup != nil {
				failureCleanup()
			}
			client, cleanup, err = nil, nil, fmt.Errorf("节点探测内核启动失败")
		}
	}()
	if node.AllowInsecure && node.Security != "reality" && node.PinnedPeerCertSHA256 == "" && !allowStdTLSProbe {
		return nil, nil, fmt.Errorf("已禁止使用 Go 标准 TLS 探针获取节点证书指纹")
	}
	if allowStdTLSProbe {
		node, err = e.PrepareNode(ctx, node)
		if err != nil {
			return nil, nil, err
		}
	}
	raw, err := configgen.BuildNodeDialerWithSettings(node, set)
	if err != nil {
		return nil, nil, err
	}
	cfg, err := core.LoadConfig("json", bytes.NewReader(raw))
	if err != nil {
		return nil, nil, fmt.Errorf("节点探测配置无效")
	}
	// 加载 JSON 会插入进程级日志记录器。切勿在此处实例化该日志记录器：
	// 否则会替换活动核心的收集器和级别设置。
	loggerType := string((&xlog.Config{}).ProtoReflect().Descriptor().FullName())
	apps := cfg.App[:0]
	for _, app := range cfg.App {
		if app.Type != loggerType {
			apps = append(apps, app)
		}
	}
	cfg.App = apps
	proxyConfig := cfg.Outbound[0]
	cfg.Outbound = nil

	e.mu.Lock()
	defer e.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	inst := e.inst
	temporary := inst == nil
	if temporary {
		// 空闲宿主只有 dispatcher/managers，没有监听器、日志模块、
		// 用户路由或运行中的引擎状态。已连接时应复用真实宿主：
		// core.New 会替换 Xray 的全局 DNS/dialer 绑定。
		inst, err = core.NewWithContext(ctx, cfg)
		if err != nil {
			return nil, nil, fmt.Errorf("无法创建节点探测宿主")
		}
	}
	closeHost := func() {
		if temporary {
			_ = inst.Close()
		}
	}
	failureCleanup = closeHost
	rawHandler, err := proxyoutbound.NewHandler(inst.Ctx, proxyConfig, inst.Policy, inst.Stats, core.NewOutboundProxy)
	if err != nil {
		closeHost()
		return nil, nil, fmt.Errorf("无法创建节点探测出站")
	}
	handler := &inspectionOutbound{Handler: rawHandler, tag: fmt.Sprintf("ip-inspection:%d", inspectionSequence.Add(1))}
	failureCleanup = func() { _ = handler.Close(); closeHost() }
	manager := inst.Outbound
	if err := manager.AddHandler(ctx, handler); err != nil {
		_ = handler.Close()
		closeHost()
		return nil, nil, fmt.Errorf("无法注册节点探测出站")
	}
	removeOutbound := func() {
		// 在固定版本的 Xray 中，RemoveHandler 不会关闭 handler。
		_ = manager.RemoveHandler(context.WithoutCancel(ctx), handler.tag)
		_ = handler.Close()
		closeHost()
	}
	failureCleanup = removeOutbound
	lookupContext, cancel := context.WithCancel(ctx)
	transport := &http.Transport{
		// Proxy 有意保持为 nil；ProxyFromEnvironment 可能将此请求发送到
		// 当前系统代理，而不是所选节点。
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: 10 * time.Second,
		DialContext: func(dialContext context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" && network != "tcp4" && network != "tcp6" {
				return nil, fmt.Errorf("节点探测仅支持 TCP")
			}
			if err := lookupContext.Err(); err != nil {
				return nil, err
			}
			destination, err := xnet.ParseDestination("tcp:" + address)
			if err != nil {
				return nil, err
			}
			connectionContext, stop := context.WithCancel(dialContext)
			stopParent := context.AfterFunc(lookupContext, stop)
			connectionContext = session.SetForcedOutboundTagToContext(connectionContext, handler.tag)
			tracker := newInspectionErrorTracker(node)
			connectionContext = session.TrackedConnectionError(connectionContext, tracker)
			conn, err := core.Dial(connectionContext, inst, destination)
			if err != nil {
				stopParent()
				stop()
				return nil, err
			}
			var closeOnce sync.Once
			var closeError error
			closePipe := func() error {
				closeOnce.Do(func() { closeError = conn.Close() })
				return closeError
			}
			stopClose := context.AfterFunc(connectionContext, func() { _ = closePipe() })
			owned := &inspectionConnection{
				Conn: conn, ctx: connectionContext, tracker: tracker,
				cancel: stop, stopParent: stopParent, stopClose: stopClose, closePipe: closePipe,
			}
			return owned, nil
		},
	}
	var once sync.Once
	cleanup = func() {
		once.Do(func() {
			cancel()
			transport.CloseIdleConnections()
			removeOutbound()
		})
	}
	failureCleanup = cleanup
	client = &http.Client{
		Transport:     transport,
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return client, cleanup, nil
}

type inspectionConnection struct {
	net.Conn
	ctx                   context.Context
	tracker               *inspectionErrorTracker
	cancel                context.CancelFunc
	stopParent, stopClose func() bool
	closePipe             func() error
	once                  sync.Once
}

func (c *inspectionConnection) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	return n, c.refineError(err)
}

func (c *inspectionConnection) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	return n, c.refineError(err)
}

func (c *inspectionConnection) refineError(err error) error {
	if err == nil || !ambiguousInspectionError(err) {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if c.ctx != nil && c.ctx.Err() != nil {
		return err
	}
	if cause := c.tracker.Err(); cause != nil {
		return cause
	}
	return err
}

func ambiguousInspectionError(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, io.ErrClosedPipe) || errors.Is(err, net.ErrClosed)
}

func (c *inspectionConnection) Close() error {
	var err error
	c.once.Do(func() {
		if c.stopClose != nil {
			c.stopClose()
		}
		c.stopParent()
		c.cancel()
		err = c.closePipe()
	})
	return err
}
