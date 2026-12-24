package main

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func editionManifest() string { return "yyq-windows-" + edition + ".json" }

const pcVersion = "1.0.3"
const pcBuild = 1003
const project = "1917669648-collab/YouyuQin"
const releasesPage = "https://github.com/" + project + "/releases"
const releaseIndex = "https://api.github.com/repos/" + project + "/releases?per_page=100"

//go:embed release.b64
var publicKey string

type updateInfo struct {
	Platform, Channel, Version, Tag, Asset, SHA256, Notes string
	Build, Min                                            int
	Size                                                  int64
	signed                                                []byte
}
type ghRelease struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []struct{ Name string }
}

var invalidUpdate = errors.New("更新签名或文件校验失败，已取消")
var pcTag = regexp.MustCompile(`^pc-[0-9]+[.][0-9]+[.][0-9]+(-test)?$`)
var exeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,95}[.]exe$`)

func unseal(doc []byte, pub string) (*updateInfo, error) {
	var box struct{ Data, Signature []byte }
	if len(doc) > 16384 || json.Unmarshal(doc, &box) != nil {
		return nil, invalidUpdate
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pub))
	if err != nil {
		return nil, invalidUpdate
	}
	key, err := x509.ParsePKIXPublicKey(raw)
	k, ok := key.(*rsa.PublicKey)
	sum := sha256.Sum256(box.Data)
	if err != nil || !ok || rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], box.Signature) != nil {
		return nil, invalidUpdate
	}
	var m updateInfo
	if json.Unmarshal(box.Data, &m) != nil || m.Platform != "windows" || !pcTag.MatchString(m.Tag) || m.Tag != "pc-"+m.Version || !exeName.MatchString(m.Asset) || m.Size <= 0 || m.Size > 128<<20 || m.Build <= 0 || m.Min <= 0 || !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(m.SHA256) {
		return nil, invalidUpdate
	}
	want := "stable"
	if strings.HasSuffix(m.Tag, "-test") {
		want = "test"
	}
	if want != m.Channel {
		return nil, invalidUpdate
	}
	m.signed = doc
	return &m, nil
}
func allowedURL(u *url.URL) bool {
	host := u.Hostname()
	return u.Scheme == "https" && u.User == nil && u.Port() == "" && (host == "github.com" || host == "api.github.com" || host == "release-assets.githubusercontent.com" || host == "objects.githubusercontent.com")
}
func streamUpdate(path string, limit int64, out io.Writer, timeout time.Duration) error {
	client := http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || !allowedURL(req.URL) {
			return invalidUpdate
		}
		return nil
	}}
	req, err := http.NewRequest("GET", path, nil)
	if err != nil || !allowedURL(req.URL) {
		return invalidUpdate
	}
	req.Header.Set("User-Agent", "YouyuQin-Updates")
	res, err := client.Do(req)
	if err != nil {
		return errors.New("连接 GitHub 失败，请稍后重试")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("GitHub 返回 %d，请稍后重试", res.StatusCode)
	}
	n, err := io.Copy(out, io.LimitReader(res.Body, limit+1))
	if err != nil || n > limit {
		return errors.New("下载中断或文件过大")
	}
	return nil
}
func fetchUpdate(path string, limit int64) ([]byte, error) {
	var b strings.Builder
	err := streamUpdate(path, limit, &b, 18*time.Second)
	return []byte(b.String()), err
}
func findPC(test bool, fetch func(string, int64) ([]byte, error), pub string) (*updateInfo, error) {
	index, err := fetch(releaseIndex, 8<<20)
	if err != nil {
		return nil, err
	}
	var releases []ghRelease
	if json.Unmarshal(index, &releases) != nil || releases == nil {
		return nil, invalidUpdate
	}
	var best *updateInfo
	seen := map[bool]bool{}
	for _, r := range releases {
		if r.Draft || !pcTag.MatchString(r.Tag) || r.Prerelease != strings.HasSuffix(r.Tag, "-test") || r.Prerelease && !test || seen[r.Prerelease] {
			continue
		}
		names := map[string]bool{}
		for _, a := range r.Assets {
			names[a.Name] = true
		}
		if !names[editionManifest()] {
			continue
		}
		doc, e := fetch(releasesPage+"/download/"+r.Tag+"/"+editionManifest(), 16384)
		if e != nil {
			return nil, e
		}
		m, e := unseal(doc, pub)
		if e != nil || m.Tag != r.Tag || !names[m.Asset] {
			return nil, invalidUpdate
		}
		seen[r.Prerelease] = true
		if canUpgrade(m) && (best == nil || m.Build > best.Build) {
			best = m
		}
	}
	return best, nil
}
func verifyProgram(path string, m *updateInfo) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, m.Size+1))
	if err != nil || n != m.Size || fmt.Sprintf("%x", hash.Sum(nil)) != m.SHA256 {
		return invalidUpdate
	}
	return nil
}

// Both the update dialog and the detached installer must reject older
// release lines, even if a maintenance release has a larger build number.
func canUpgrade(m *updateInfo) bool {
	return m != nil && strings.HasSuffix(m.Asset, "-"+edition+".exe") && newerPC(m, pcVersion, pcBuild)
}
func newerPC(m *updateInfo, version string, build int) bool {
	if m == nil || m.Min > 10 || m.Build <= build {
		return false
	}
	parse := func(s string) ([3]uint64, bool) {
		var v [3]uint64
		parts := strings.Split(strings.TrimSuffix(s, "-test"), ".")
		if len(parts) != 3 {
			return v, false
		}
		for i, x := range parts {
			n, e := strconv.ParseUint(x, 10, 32)
			if e != nil {
				return v, false
			}
			v[i] = n
		}
		return v, true
	}
	next, ok := parse(m.Version)
	current, valid := parse(version)
	if !ok || !valid {
		return false
	}
	for i := range next {
		if next[i] != current[i] {
			return next[i] > current[i]
		}
	}
	return strings.HasSuffix(version, "-test") && !strings.HasSuffix(m.Version, "-test")
}
