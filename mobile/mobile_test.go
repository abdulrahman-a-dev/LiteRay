package mobile

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseAndBuild(t *testing.T) {
	out, err := ParseLinks("trojan://pw@example.net:443?sni=example.net#t1\nss://YWVzLTI1Ni1nY206cHc=@example.net:8388#s1\nnot a link")
	if err != nil {
		t.Fatal(err)
	}
	var servers []json.RawMessage
	if err := json.Unmarshal([]byte(out), &servers); err != nil || len(servers) != 2 {
		t.Fatalf("want 2 servers, got %d err=%v out=%s", len(servers), err, out)
	}
	cfg, err := BuildConfig("{}", string(servers[0]))
	if err != nil || !strings.Contains(cfg, `"tun"`) {
		t.Fatalf("bad config err=%v cfg=%.200s", err, cfg)
	}
	if _, err := BuildConfig("{}", "garbage"); err == nil {
		t.Fatal("want error for garbage server")
	}
}

func TestDecodeEncodeLink(t *testing.T) {
	const raw = "vless://id@h.com:443?security=tls&type=ws&path=%2Fw&sni=a.com&keep=1#nm"
	fj, err := DecodeLink(raw)
	if err != nil || !strings.Contains(fj, `"Network":"ws"`) {
		t.Fatalf("decode err=%v %s", err, fj)
	}
	out, err := EncodeLink(raw, `{"Name":"New","Port":"8443","Insecure":true}`)
	if err != nil || !strings.Contains(out, "h.com:8443") || !strings.Contains(out, "keep=1") || !strings.HasSuffix(out, "#New") || !strings.Contains(out, "allowInsecure=1") {
		t.Fatalf("encode err=%v %s", err, out)
	}
	if _, err := EncodeLink("junk", "{}"); err == nil {
		t.Fatal("want error")
	}
}
