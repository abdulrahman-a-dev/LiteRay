package core

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"literay/internal/link"
	"literay/internal/store"

	M "github.com/sagernet/sing/common/metadata"
)

const testURL = "https://www.gstatic.com/generate_204"

// Result of one latency test: Ms > 0 on success, else Err is set.
type Result struct {
	Ms  int
	Err string
}

// URLTest tests servers 5 at a time through a temporary sing-box. active is
// the running TUN instance (may be nil) so tests can bind to the real NIC.
// onResult is called per server as results arrive.
func URLTest(cfg store.Config, servers []link.Server, active *Instance, onResult func(i int, r Result)) error {
	if len(servers) == 0 {
		return nil
	}
	conf, err := BuildTest(cfg, servers, active.DefaultInterface())
	if err != nil {
		return err
	}
	inst, err := Start(conf)
	if err != nil {
		return err
	}
	defer inst.Close()

	// Ping = TCP connect time to the server's own host:port (not a request
	// through it to a third-party site). UDP-only protocols can't be TCP-pinged,
	// so they still time a request through the server.
	direct, ok := inst.Box.Outbound().Outbound("ping")
	if !ok {
		return errors.New("ping outbound not created")
	}
	sem := make(chan struct{}, 5)
	var wg sync.WaitGroup
	for i := range servers {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer func() { <-sem; wg.Done() }()
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			start := time.Now()
			var err error
			if t := servers[i].Type; t == "hysteria2" || t == "tuic" {
				err = proxiedGet(ctx, inst, "t"+strconv.Itoa(i))
			} else {
				var conn net.Conn
				if conn, err = direct.DialContext(ctx, "tcp", M.ParseSocksaddrHostPort(servers[i].Host, uint16(servers[i].Port))); err == nil {
					conn.Close()
				}
			}
			if err != nil {
				onResult(i, Result{Err: "timeout"})
				return
			}
			ms := int(time.Since(start).Milliseconds())
			if ms < 1 {
				ms = 1
			}
			onResult(i, Result{Ms: ms})
		}(i)
	}
	wg.Wait()
	return nil
}

// proxiedGet fetches testURL through outbound tag.
func proxiedGet(ctx context.Context, inst *Instance, tag string) error {
	ob, ok := inst.Box.Outbound().Outbound(tag)
	if !ok {
		return errors.New("outbound not created")
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return ob.DialContext(ctx, network, M.ParseSocksaddr(addr))
		},
		DisableKeepAlives: true,
	}
	defer tr.CloseIdleConnections()
	req, _ := http.NewRequestWithContext(ctx, "GET", testURL, nil)
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return err
	}
	io.Copy(io.Discard, resp.Body)
	return resp.Body.Close()
}

const speedURL = "https://speed.cloudflare.com/__down?bytes=25000000" // Cloudflare 403s above 25 MB

// SpeedTest downloads through server for up to 10s and returns Mbit/s.
func SpeedTest(cfg store.Config, server link.Server, active *Instance) (float64, error) {
	conf, err := BuildTest(cfg, []link.Server{server}, active.DefaultInterface())
	if err != nil {
		return 0, err
	}
	inst, err := Start(conf)
	if err != nil {
		return 0, err
	}
	defer inst.Close()
	ob, ok := inst.Box.Outbound().Outbound("t0")
	if !ok {
		return 0, &httpError{"outbound not created"}
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return ob.DialContext(ctx, network, M.ParseSocksaddr(addr))
		},
		DisableKeepAlives: true,
	}
	defer tr.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", speedURL, nil)
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, &httpError{resp.Status}
	}
	// Time only the body so handshake latency doesn't drag the number down.
	start := time.Now()
	stop := time.AfterFunc(10*time.Second, cancel)
	defer stop.Stop()
	n, _ := io.Copy(io.Discard, resp.Body) // ends on EOF or the 10s cut-off
	sec := time.Since(start).Seconds()
	if n == 0 || sec <= 0 {
		return 0, &httpError{"no data"}
	}
	return float64(n) * 8 / sec / 1e6, nil
}

// DownloadEgyptRules fetches the geoip-eg rule-set into dataDir.
func DownloadEgyptRules(dataDir string) error {
	const u = "https://raw.githubusercontent.com/SagerNet/sing-geoip/rule-set/geoip-eg.srs"
	c := &http.Client{Timeout: 30 * time.Second}
	resp, err := c.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return &httpError{resp.Status}
	}
	path := EgyptRuleFile(dataDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

type httpError struct{ status string }

func (e *httpError) Error() string { return "download failed: " + e.status }
