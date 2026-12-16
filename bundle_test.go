package main

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sample() credentials {
	return credentials{Sota: "11111111-2222-4333-8444-555555555555", Happ: []profile{{"https://example.invalid/test", true, false}}}
}
func TestProfiles(t *testing.T) {
	if !sample().valid() {
		t.Fatal("valid test profile rejected")
	}
	for _, bad := range []string{"http://example.invalid", "https://", "file://test", "https://u:pass@example.invalid/foo", "https://example.invalid/\narg", "https://example.invalid/arg\""} {
		c := sample()
		c.Happ[0].URL = bad
		if c.valid() {
			t.Fatal("accepted unsafe URL")
		}
	}
	c := sample()
	c.Happ = append(c.Happ, c.Happ[0])
	if c.valid() {
		t.Fatal("duplicate profile")
	}
}
func TestVault(t *testing.T) {
	seed := append([]byte("VPN1"), make([]byte, 28)...)
	key, _ := pbkdf2.Key(sha256.New, "12345123451234512345", seed[4:20], 600000, 32)
	b, _ := aes.NewCipher(key)
	g, _ := cipher.NewGCM(b)
	p, _ := json.Marshal(sample())
	raw := append(seed, g.Seal(nil, seed[20:32], p, seed[:20])...)
	c, e := unlock(raw, "12345-12345-12345-12345")
	if e != nil || c.Sota != sample().Sota {
		t.Fatal("valid vault failed")
	}
	if _, e = unlock(raw, "12345123451234512346"); e == nil {
		t.Fatal("wrong code accepted")
	}
	raw[45] ^= 1
	if _, e = unlock(raw, "12345123451234512345"); e == nil {
		t.Fatal("modified vault accepted")
	}
	if _, e = unlock(raw[:20], ""); e == nil {
		t.Fatal("truncated vault accepted")
	}
}
func TestPlatforms(t *testing.T) {
	for _, c := range []struct {
		cpu   string
		build uint32
		want  string
	}{{"AMD64", 19045, "x64"}, {"ARM64", 26100, "arm64"}, {"ARM64", 19045, ""}, {"x86", 26100, ""}, {"AMD64", 17000, ""}} {
		got, _ := pickArch(c.cpu, c.build)
		if got != c.want {
			t.Error(c.cpu, c.build, got)
		}
	}
}
func TestExit(t *testing.T) {
	for _, code := range []uint32{0, 3010, 1638, 0x80070666, 1, 1223, 1603} {
		r, ok := checkExit(code, false)
		if r != (code == 3010) || ok != (code == 0 || r) {
			t.Error(code)
		}
		_, ok = checkExit(code, true)
		if ok != (code == 0 || r || code == 1638 || code == 0x80070666) {
			t.Error(code)
		}
	}
}
func TestIntegrity(t *testing.T) {
	d := t.TempDir()
	a := asset{Name: "payload.exe", Hash: fmt.Sprintf("%x", sha256.Sum256([]byte("good")))}
	if _, e := writeVerified(d, a, strings.NewReader("corrupt")); e == nil {
		t.Fatal("accepted tampered file")
	}
	if _, e := writeVerified(d, a, strings.NewReader("good")); e != nil {
		t.Fatal(e)
	}
	if _, e := writeVerified(d, a, strings.NewReader("good")); e == nil {
		t.Fatal("overwrote existing file")
	}
}
func TestMSIX(t *testing.T) {
	for i := range 5 {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		f, _ := w.Create("AppxManifest.xml")
		name, pub := packageName, publisher
		if i == 1 {
			name = "OpenAI.ChatGPT"
		}
		if i == 2 {
			pub = "CN=Unknown"
		}
		fmt.Fprintf(f, `<Package><Identity Name="%s" Publisher="%s" ProcessorArchitecture="x64" Version="26.12.2.0"/></Package>`, name, pub)
		if i != 3 {
			sig, _ := w.Create("AppxSignature.p7x")
			sig.Write([]byte("placeholder"))
		}
		w.Close()
		a := "x64"
		if i == 4 {
			a = "arm64"
		}
		_, e := validateMSIX(bytes.NewReader(buf.Bytes()), int64(buf.Len()), a)
		if (e == nil) != (i == 0) {
			t.Error("MSIX case", i, e)
		}
	}
}
func TestVersions(t *testing.T) {
	if !newer("26.12.2.0", "26.9.20.1") || newer("26.12.2.0", "26.12.2.0") || newer("", "26.1.1.0") {
		t.Fatal("version ordering")
	}
}
func TestLocalBundle(t *testing.T) {
	path := os.Getenv("CHECK_LOCAL_SETUP")
	if path == "" {
		t.Skip("no local build")
	}
	z, e := zip.OpenReader(path)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	if z.Comment != offlineMarker {
		t.Fatal("wrong artifact")
	}
	data, e := vault(&z.Reader)
	if e != nil {
		t.Fatal(e)
	}
	code, e := os.ReadFile(os.Getenv("CHECK_LOCAL_CODE"))
	if e != nil {
		t.Fatal(e)
	}
	keys, e := unlock(data, string(code))
	if e != nil {
		t.Fatal(e)
	}
	if !keys.valid() {
		t.Fatal("invalid credentials")
	}
	t.Logf("Validated encrypted vault: %d subscriptions, Sota OK", len(keys.Happ))
	for _, a := range []asset{vc, happ["x64"], happ["arm64"], sota} {
		f, e := z.Open(a.Name)
		if e != nil {
			t.Fatal(e)
		}
		_, e = writeVerified(t.TempDir(), a, f)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	for _, arch := range []string{"x64", "arm64"} {
		f, e := os.Open(filepath.Join("..", arch+".testzip"))
		if e != nil {
			continue
		}
		stat, _ := f.Stat()
		v, e := validateMSIX(f, stat.Size(), arch)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		t.Log(arch, v)
	}
}
