// Package update asks GitHub whether a newer LiteRay release exists and
// installs it in place of the running exe.
package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const Repo = "abdulrahman-a-dev/LiteRay"

// Release is a newer GitHub release and its literay.exe asset.
type Release struct {
	Tag, Page string
	URL       string // literay.exe download, "" if the release has none
	SHA256    string // hex digest GitHub reports for the asset
}

// Check returns the latest release when it is newer than current, or a zero
// Release when current is up to date.
func Check(current string) (Release, error) {
	c := &http.Client{Timeout: 15 * time.Second}
	resp, err := c.Get("https://api.github.com/repos/" + Repo + "/releases/latest")
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub: %s", resp.Status)
	}
	var rel struct {
		Tag    string `json:"tag_name"`
		Page   string `json:"html_url"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return Release{}, err
	}
	if !Newer(rel.Tag, current) {
		return Release{}, nil
	}
	r := Release{Tag: rel.Tag, Page: rel.Page}
	for _, a := range rel.Assets {
		if strings.EqualFold(a.Name, "literay.exe") {
			r.URL, r.SHA256 = a.URL, strings.TrimPrefix(a.Digest, "sha256:")
		}
	}
	return r, nil
}

// Download saves r's exe to exe+".new", checking its SHA-256 when GitHub gave one.
// progress gets the bytes written so far and the total (-1 if unknown).
func Download(r Release, exe string, progress func(done, total int64)) error {
	c := &http.Client{Timeout: 10 * time.Minute}
	resp, err := c.Get(r.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}
	f, err := os.Create(exe + ".new")
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h, &counter{total: resp.ContentLength, fn: progress}), resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && r.SHA256 != "" && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), r.SHA256) {
		err = fmt.Errorf("download is corrupt (checksum mismatch)")
	}
	if err != nil {
		os.Remove(exe + ".new")
	}
	return err
}

type counter struct {
	done, total int64
	fn          func(done, total int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.done += int64(len(p))
	c.fn(c.done, c.total)
	return len(p), nil
}

// Apply puts exe+".new" in place of exe. Windows lets a running exe be renamed,
// so the old one moves to exe+".old" (deleted by Cleanup on the next start).
func Apply(exe string) error {
	os.Remove(exe + ".old")
	if err := os.Rename(exe, exe+".old"); err != nil {
		return err
	}
	if err := os.Rename(exe+".new", exe); err != nil {
		os.Rename(exe+".old", exe) // put the working exe back
		return err
	}
	return nil
}

// Cleanup removes what an earlier update left behind.
func Cleanup(exe string) {
	os.Remove(exe + ".old")
	os.Remove(exe + ".new")
}

// Newer reports whether version latest ("v1.2.0") is above current ("1.1.0").
func Newer(latest, current string) bool {
	l, c := parts(latest), parts(current)
	for i := range 3 {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func parts(v string) [3]int {
	var p [3]int
	v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "-") // drop "-beta" etc.
	for i, s := range strings.SplitN(v, ".", 3) {
		p[i], _ = strconv.Atoi(s)
	}
	return p
}
