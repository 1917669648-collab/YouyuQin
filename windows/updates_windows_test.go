package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestReleasePolicy(t *testing.T) {
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pub := base64.StdEncoding.EncodeToString(der)
	m := updateInfo{Platform: "windows", Asset: "YouyuQin-" + edition + ".exe", Version: "99.1.0-test", Tag: "pc-99.1.0-test", Channel: "test", Min: 10, Build: pcBuild + 1, Size: 1, SHA256: fmt.Sprintf("%x", sha256.Sum256(nil))}
	sign := func() []byte {
		data, _ := json.Marshal(m)
		h := sha256.Sum256(data)
		sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
		doc, _ := json.Marshal(struct{ Data, Signature []byte }{data, sig})
		return doc
	}
	index := []byte(fmt.Sprintf(`[{"tag_name":"mobile-9.0.0"},{"tag_name":"pc-99.1.0-test","prerelease":true,"assets":[{"name":"%s"},{"name":"%s"}]}]`, editionManifest(), m.Asset))
	fetch := func(path string, _ int64) ([]byte, error) {
		if path == releaseIndex {
			return index, nil
		}
		return sign(), nil
	}
	if got, e := findPC(false, fetch, pub); e != nil || got != nil {
		t.Fatal(got, e)
	}
	if got, e := findPC(true, fetch, pub); e != nil || got == nil {
		t.Fatal(got, e)
	}
	if _, e := unseal(sign(), publicKey); e == nil {
		t.Fatal("untrusted signer")
	}
	bad := sign()
	bad[20] ^= 1
	if _, e := unseal(bad, pub); e == nil {
		t.Fatal("modified")
	}
	m.Build = pcBuild
	if got, e := findPC(true, fetch, pub); e != nil || got != nil {
		t.Fatal("same build")
	}
	m.Build--
	if got, e := findPC(true, fetch, pub); e != nil || got != nil {
		t.Fatal("downgrade")
	}
	for _, asset := range []string{"../song.exe", "program.zip", "song.json", "mobile.apk"} {
		m.Asset = asset
		if _, e := unseal(sign(), pub); e == nil {
			t.Fatal(asset)
		}
	}
	for _, raw := range []string{"http://github.com", "https://github.com.example", "https://github.com@localhost", "https://github.com:444"} {
		u, _ := url.Parse(raw)
		if allowedURL(u) {
			t.Fatal(raw)
		}
	}
}

func TestUpgradeRetainsLibrary(t *testing.T) {
	for _, test := range []string{"healthy", "crash", "corrupt"} {
		t.Run(test, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, ".yyq-123")
			write := func(p, s string) {
				if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
					t.Fatal(e)
				}
				if e := os.WriteFile(p, []byte(s), 0600); e != nil {
					t.Fatal(e)
				}
			}
			assert := func(p, s string) {
				b, e := os.ReadFile(p)
				if e != nil || string(b) != s {
					t.Fatal(p, e, string(b))
				}
			}
			files := []string{"scores/我的曲谱.json", "preferences.json", "background.img", "themes/custom.json", "updates.json", "groups.json", "preview-banks/Lyre.yyqpcm"}
			for _, f := range files {
				write(filepath.Join(root, f), f)
			}
			exe := filepath.Join(root, "YouyuQin.exe")
			write(exe, "old")
			next := "new"
			if test == "corrupt" {
				next = "bad"
			}
			write(filepath.Join(dir, "new.bin"), next)
			m := &updateInfo{Size: 3, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("new")))}
			called := false
			err := replacePC(exe, dir, m, func(p, d string) bool { called = true; assert(p, "new"); return test == "healthy" })
			if (err == nil) != (test == "healthy") || called == (test == "corrupt") {
				t.Fatal(test, err)
			}
			if test == "healthy" {
				assert(exe, "new")
				assert(filepath.Join(dir, "previous.exe"), "old")
			} else {
				assert(exe, "old")
			}
			for _, f := range files {
				assert(filepath.Join(root, f), f)
			}
		})
	}
}

func TestLocalUpdateOffer(t *testing.T) {
	for _, tc := range []struct {
		version string
		build   int
		want    bool
	}{
		{"0.9.2", 902, false}, {"0.9.3", 1000, false}, {"1.0.0", 999, false},
		{"1.0.0", 1000, true}, {"1.1.0", 1001, true},
	} {
		if got := newerPC(&updateInfo{Version: tc.version, Build: tc.build, Min: 10}, "1.0.0-test", 999); got != tc.want {
			t.Errorf("%s build %d: %v", tc.version, tc.build, got)
		}
	}
	if newerPC(&updateInfo{Version: "1.0.0-test", Build: 1001, Min: 10}, "1.0.0", 1000) {
		t.Fatal("stable to older test")
	}
	if pcBuild <= 902 {
		t.Fatal("local build below public release")
	}
}
