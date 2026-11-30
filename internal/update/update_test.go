package update

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"v1.2.0", "1.1.0", true},
		{"v1.10.0", "1.9.3", true},
		{"v1.1.0", "1.1.0", false},
		{"v1.0.9", "1.1.0", false},
		{"v2.0.0-beta", "1.9.0", true},
		{"", "1.1.0", false},
	} {
		if got := Newer(c.latest, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.latest, c.current, got)
		}
	}
}

func TestDownloadApply(t *testing.T) {
	body := []byte("new exe")
	sum := sha256.Sum256(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(body) }))
	defer srv.Close()
	exe := filepath.Join(t.TempDir(), "literay.exe")
	os.WriteFile(exe, []byte("old exe"), 0o644)

	var got int64
	progress := func(done, total int64) { got = done }
	if err := Download(Release{URL: srv.URL, SHA256: "00"}, exe, progress); err == nil {
		t.Fatal("bad checksum accepted")
	}
	if _, err := os.Stat(exe + ".new"); !os.IsNotExist(err) {
		t.Fatal("corrupt download left behind")
	}
	if err := Download(Release{URL: srv.URL, SHA256: hex.EncodeToString(sum[:])}, exe, progress); err != nil {
		t.Fatal(err)
	}
	if got != int64(len(body)) {
		t.Fatalf("progress = %d, want %d", got, len(body))
	}
	if err := Apply(exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new exe" {
		t.Fatalf("exe = %q", b)
	}
	Cleanup(exe)
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Fatal(".old not cleaned up")
	}
}
