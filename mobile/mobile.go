// Package mobile is the gomobile-bind facade over LiteRay's parsing and
// config code. Every exported function only uses types gomobile can bind:
// string, int, bool, []byte and error. Structured data crosses the boundary
// as JSON text.
package mobile

import (
	"encoding/json"
	"fmt"
	"strings"

	"literay/internal/core"
	"literay/internal/link"
	"literay/internal/store"
)

// Server is the JSON shape of one parsed server returned by ParseLinks.
type Server struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	Address string `json:"address"`
	Link    string `json:"link"`
}

// ParseLinks parses a blob of share links (one per line, or a base64
// subscription body) and returns a JSON array of Server objects. Links that
// fail to parse are skipped; an error is returned only when no link could
// be parsed at all.
func ParseLinks(text string) (string, error) {
	var out []Server
	var firstErr error
	for _, raw := range core.ParseSubscription(text) {
		srv, err := link.Parse(raw)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("bad share link: %w", err)
			}
			continue
		}
		out = append(out, Server{
			Name:    srv.Name,
			Type:    srv.Type,
			Host:    srv.Host,
			Port:    srv.Port,
			Address: srv.Address(),
			Link:    raw,
		})
	}
	if len(out) == 0 {
		if firstErr != nil {
			return "", firstErr
		}
		return "", fmt.Errorf("no share links found")
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// DecodeLink splits a share link into the editable fields the Windows editor
// shows and returns them as JSON (keys are the link.Fields names).
func DecodeLink(raw string) (string, error) {
	f, err := link.Decode(raw)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(f)
	return string(b), err
}

// EncodeLink rebuilds a share link from fieldsJSON laid over the original
// link, so query params and vmess keys the form doesn't show survive an edit.
func EncodeLink(raw, fieldsJSON string) (string, error) {
	f, err := link.Decode(raw)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal([]byte(fieldsJSON), &f); err != nil {
		return "", fmt.Errorf("bad fields JSON: %w", err)
	}
	out := f.Encode()
	if _, err := link.Parse(out); err != nil {
		return "", err
	}
	return out, nil
}

// settings is store.Config plus the few fields the mobile side supplies that
// desktop keeps elsewhere.
type settings struct {
	store.Config
	// DataDir holds downloaded rule-sets (Egypt direct) and is not part of
	// the store file, so it rides along in the settings JSON.
	DataDir string `json:"data_dir,omitempty"`
}

// settingsFromJSON builds the settings from JSON, filling defaults for any
// missing field.
func settingsFromJSON(settingsJSON string) (settings, error) {
	s := settings{Config: *store.Defaults()}
	if strings.TrimSpace(settingsJSON) != "" {
		if err := json.Unmarshal([]byte(settingsJSON), &s); err != nil {
			return s, fmt.Errorf("bad settings JSON: %w", err)
		}
	}
	d := store.Defaults()
	if s.Config.Mode == "" {
		s.Config.Mode = d.Mode
	}
	if s.Config.Stack == "" {
		s.Config.Stack = d.Stack
	}
	if s.Config.RemoteDNS == "" {
		s.Config.RemoteDNS = d.RemoteDNS
	}
	if s.Config.DirectDNS == "" {
		s.Config.DirectDNS = d.DirectDNS
	}
	return s, nil
}

// serverFromJSON accepts a share link ("vless://..."), a ParseLinks server
// object, or a bare sing-box outbound object (one with a "type"). It returns
// the link.Server and the share link, when one is known.
func serverFromJSON(serverJSON string) (link.Server, string, error) {
	s := strings.TrimSpace(serverJSON)
	if s == "" {
		return link.Server{}, "", fmt.Errorf("empty server")
	}
	if !strings.HasPrefix(s, "{") {
		if !strings.Contains(s, "://") {
			return link.Server{}, "", fmt.Errorf("not a share link or JSON object")
		}
		srv, err := link.Parse(s)
		if err != nil {
			return link.Server{}, "", err
		}
		return srv, s, nil
	}

	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber() // keep large integers (e.g. vmess alterId) exact
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		return link.Server{}, "", fmt.Errorf("bad server JSON: %w", err)
	}

	name, _ := obj["name"].(string)
	host, _ := obj["host"].(string)
	raw, _ := obj["link"].(string)
	port, _ := toInt(obj["port"])

	if ob, ok := obj["outbound"].(map[string]any); ok && ob != nil {
		srv := link.Server{Name: name, Host: host, Port: port, Outbound: ob}
		srv.Type, _ = ob["type"].(string)
		if srv.Type == "" {
			return srv, "", fmt.Errorf("server outbound has no type")
		}
		return srv, raw, nil
	}

	if typ, _ := obj["type"].(string); typ != "" {
		srv := link.Server{Name: name, Type: typ, Host: host, Port: port, Outbound: obj}
		if h, _ := obj["server"].(string); h != "" {
			srv.Host = h
		}
		if p, ok := toInt(obj["server_port"]); ok {
			srv.Port = p
		}
		return srv, raw, nil
	}

	return link.Server{}, "", fmt.Errorf("server JSON has neither a link, an outbound, nor a type")
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	}
	return 0, false
}

// BuildConfig turns the settings JSON (any subset of store.Config fields,
// plus "data_dir") and a server JSON into the sing-box config JSON the core
// should run. serverJSON may be a share link, a ParseLinks server object, or
// a raw sing-box outbound object; "" yields a direct-only config.
func BuildConfig(settingsJSON string, serverJSON string) (string, error) {
	s, err := settingsFromJSON(settingsJSON)
	if err != nil {
		return "", err
	}

	proxy := map[string]any{"type": "direct"}
	if strings.TrimSpace(serverJSON) != "" {
		var srv link.Server
		srv, _, err = serverFromJSON(serverJSON)
		if err != nil {
			return "", err
		}
		proxy = srv.Outbound
		if proxy == nil {
			return "", fmt.Errorf("server has no outbound options")
		}
	}

	conf, err := core.BuildWithProxy(s.Config, proxy, s.DataDir)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(conf)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// FetchSub downloads a subscription URL and returns its share links as a
// JSON array of strings. Base64 and plain-text subscriptions both work.
func FetchSub(url string) (string, error) {
	if strings.TrimSpace(url) == "" {
		return "", fmt.Errorf("empty subscription URL")
	}
	links, err := core.FetchSubscription(url)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(links)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
