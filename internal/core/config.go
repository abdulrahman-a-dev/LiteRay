// Package core turns LiteRay settings into a sing-box config and runs it
// in-process.
package core

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"literay/internal/link"
	"literay/internal/store"
)

const (
	TunName     = "LiteRay"
	EgyptRuleID = "geoip-eg"
)

// EgyptRuleFile is where the downloaded geoip-eg rule-set lives.
func EgyptRuleFile(dataDir string) string {
	return filepath.Join(dataDir, "rules", EgyptRuleID+".srs")
}

// dnsServer turns "https://1.1.1.1/dns-query", "tls://dns.google", "8.8.8.8"
// etc. into a sing-box 1.12+ DNS server object.
func dnsServer(spec, tag string) (map[string]any, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("empty DNS server")
	}
	if spec == "local" {
		return map[string]any{"type": "local", "tag": tag}, nil
	}
	if !strings.Contains(spec, "://") {
		spec = "udp://" + spec
	}
	u, err := url.Parse(spec)
	if err != nil {
		return nil, fmt.Errorf("bad DNS server %q", spec)
	}
	typ := u.Scheme
	switch typ {
	case "udp", "tcp", "tls", "https", "quic":
	case "h3":
		typ = "h3"
	default:
		return nil, fmt.Errorf("unsupported DNS scheme %q", u.Scheme)
	}
	s := map[string]any{"type": typ, "tag": tag, "server": u.Hostname()}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, fmt.Errorf("bad DNS port %q", p)
		}
		s["server_port"] = n
	}
	if (typ == "https" || typ == "h3") && u.Path != "" && u.Path != "/dns-query" {
		s["path"] = u.Path
	}
	if typ == "h3" {
		s["type"] = "http3"
	}
	if net.ParseIP(u.Hostname()) == nil {
		s["domain_resolver"] = "direct-dns"
	}
	return s, nil
}

// Build creates the full TUN config for one server.
func Build(cfg store.Config, srv link.Server, dataDir string) (map[string]any, error) {
	return BuildWithProxy(cfg, srv.Outbound, dataDir)
}

// BuildWithProxy is Build for callers that hold a raw sing-box outbound
// object instead of a parsed link (e.g. the mobile facade). outbound is not
// modified.
func BuildWithProxy(cfg store.Config, outbound map[string]any, dataDir string) (map[string]any, error) {
	proxy := map[string]any{}
	for k, v := range outbound {
		proxy[k] = v
	}
	proxy["tag"] = "proxy"

	remote, err := dnsServer(cfg.RemoteDNS, "remote")
	if err != nil {
		return nil, err
	}
	remote["detour"] = "proxy"
	direct, err := dnsServer(cfg.DirectDNS, "direct-dns")
	if err != nil {
		return nil, err
	}
	if direct["domain_resolver"] != nil {
		return nil, fmt.Errorf("direct DNS must be an IP address")
	}

	stack := cfg.Stack
	if stack == "" {
		stack = "mixed"
	}

	rules := []any{
		map[string]any{"action": "sniff"},
		map[string]any{"protocol": "dns", "action": "hijack-dns"},
		map[string]any{"ip_is_private": true, "outbound": "direct"},
	}
	var ruleSets []any
	if cfg.EgyptDirect {
		ruleSets = append(ruleSets, map[string]any{
			"type": "local", "tag": EgyptRuleID, "format": "binary", "path": EgyptRuleFile(dataDir),
		})
		rules = append(rules,
			map[string]any{"rule_set": []string{EgyptRuleID}, "outbound": "direct"},
			map[string]any{"domain_suffix": []string{".eg"}, "outbound": "direct"},
		)
	}

	var dnsRules []any
	if len(cfg.BypassSites) > 0 {
		// Before the app rules, so a proxy-only app still reaches these sites directly.
		rules = append(rules, map[string]any{"domain_suffix": cfg.BypassSites, "outbound": "direct"})
		// Resolve them locally too, so CDNs hand out addresses near the user.
		dnsRules = append(dnsRules, map[string]any{"domain_suffix": cfg.BypassSites, "action": "route", "server": "direct-dns"})
	}

	appOutbound, final := "direct", "proxy"
	if cfg.Mode == store.ModeProxyOnly {
		appOutbound, final = "proxy", "direct"
	}
	var names, paths []string
	for _, a := range cfg.Apps {
		if a.MatchPath && a.Path != "" {
			paths = append(paths, a.Path)
		} else if a.Exe != "" {
			names = append(names, a.Exe)
		}
	}
	if len(names) > 0 {
		rules = append(rules, map[string]any{"process_name": names, "outbound": appOutbound})
	}
	if len(paths) > 0 {
		rules = append(rules, map[string]any{"process_path": paths, "outbound": appOutbound})
	}

	route := map[string]any{
		"rules":                   rules,
		"final":                   final,
		"auto_detect_interface":   true,
		"default_domain_resolver": "direct-dns",
		"find_process":            len(names)+len(paths) > 0,
	}
	if len(ruleSets) > 0 {
		route["rule_set"] = ruleSets
	}

	dns := map[string]any{
		"servers":  []any{remote, direct},
		"final":    "remote",
		"strategy": "ipv4_only",
	}
	if len(dnsRules) > 0 {
		dns["rules"] = dnsRules
	}

	return map[string]any{
		"log": map[string]any{"level": "warn", "timestamp": true},
		"dns": dns,
		"inbounds": []any{map[string]any{
			"type":           "tun",
			"tag":            "tun-in",
			"interface_name": TunName,
			"address":        []string{"172.19.0.1/30"},
			"mtu":            9000,
			"auto_route":     true,
			"strict_route":   true,
			"stack":          stack,
		}},
		"outbounds": []any{proxy, map[string]any{"type": "direct", "tag": "direct"}},
		"route":     route,
	}, nil
}

// BuildTest creates an inbound-less config holding one outbound per server
// (tags "t0".."tN") for URL testing. bindInterface is the physical NIC to
// use while the TUN is up, so tests don't loop through the active proxy.
func BuildTest(cfg store.Config, servers []link.Server, bindInterface string) (map[string]any, error) {
	direct, err := dnsServer(cfg.DirectDNS, "direct-dns")
	if err != nil {
		return nil, err
	}
	var obs []any
	for i, s := range servers {
		ob := map[string]any{}
		for k, v := range s.Outbound {
			ob[k] = v
		}
		ob["tag"] = "t" + strconv.Itoa(i)
		if bindInterface != "" {
			ob["bind_interface"] = bindInterface
		}
		obs = append(obs, ob)
	}
	if bindInterface != "" {
		direct["bind_interface"] = bindInterface
	}
	// Plain outbound used by URLTest to TCP-ping the servers themselves.
	pingOb := map[string]any{"type": "direct", "tag": "ping"}
	if bindInterface != "" {
		pingOb["bind_interface"] = bindInterface
	}
	obs = append(obs, pingOb)
	route := map[string]any{"default_domain_resolver": "direct-dns"}
	if bindInterface == "" {
		route["auto_detect_interface"] = true
	}
	return map[string]any{
		"log":       map[string]any{"level": "error"},
		"dns":       map[string]any{"servers": []any{direct}, "strategy": "ipv4_only"},
		"outbounds": obs,
		"route":     route,
	}, nil
}

// ParseSites turns user input like "https://www.Example.com/path, bank.eg"
// into bare domains ("www.example.com", "bank.eg"), deduplicated.
func ParseSites(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range strings.Fields(strings.NewReplacer(",", " ", ";", " ").Replace(text)) {
		if i := strings.Index(f, "://"); i >= 0 {
			f = f[i+3:]
		}
		f = strings.ToLower(strings.Trim(strings.SplitN(f, "/", 2)[0], "."))
		if h, _, err := net.SplitHostPort(f); err == nil {
			f = h
		}
		f = strings.TrimPrefix(strings.TrimPrefix(f, "*."), "www.") // www.x.com would miss x.com itself
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}
