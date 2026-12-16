package main

import (
	"archive/zip"
	"os"
	"testing"
	"time"
)

func TestNativeInstall(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("SMOKE_VENDOR") != "1" {
		t.Skip("installer test requires disposable runner")
	}
	arch, build, e := nativeArch()
	if arch != "x64" || e != nil {
		t.Fatal(arch, build, e)
	}
	z, e := zip.OpenReader(os.Getenv("SMOKE_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	s := installation{dir: t.TempDir(), logs: t.TempDir(), arch: arch, source: &z.Reader}
	if e = s.install(vc, "Runtime"); e != nil {
		t.Fatal(e)
	}
	h, so := programs(arch)
	for _, app := range []app{h, so} {
		path := s.ensure(app)
		if path == "" || s.failed {
			t.Fatal("installation failed", app.exe)
		}
		if s.ensure(app) != path {
			t.Fatal("repeat failed")
		}
	}
	if out, e := ps(`(Get-Item 'Registry::HKEY_CLASSES_ROOT\happ\shell\open\command').GetValue('')`, time.Minute); e != nil || out != `"`+h.locate()+`" "%1"` {
		t.Fatal("Happ URI command", out, e)
	}
}
func TestNativeClipboard(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("do not modify user clipboard")
	}
	seq, e := putClip("test-example-123")
	if e != nil {
		t.Fatal(e)
	}
	defer clearClip(seq)
	if v, e := ps(`Get-Clipboard -Raw`, 20*time.Second); e != nil || v != "test-example-123" {
		t.Fatal("clipboard round trip failed", e)
	}
	clearClip(seq)
	if v, e := ps(`Get-Clipboard -Raw`, 20*time.Second); e != nil || v != "" {
		t.Fatal("clipboard was not cleared", e)
	}
	old, e := putClip("previous value")
	if e != nil {
		t.Fatal(e)
	}
	next, e := putClip("new content")
	if e != nil {
		t.Fatal(e)
	}
	defer clearClip(next)
	clearClip(old)
	if v, e := ps(`Get-Clipboard -Raw`, 20*time.Second); e != nil || v != "new content" {
		t.Fatal("old timer cleared a newer clipboard", e)
	}
}
func TestNativeMSIX(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("SMOKE_CHATGPT") != "1" {
		t.Skip("requires disposable Windows runner")
	}
	s := installation{dir: t.TempDir(), arch: "x64"}
	if gptVersion() == "" {
		state, info := checkChatWindow()
		t.Log("Clean Windows before restore", state, info)
		if state != "missing" {
			t.Fatal("Expected missing package on clean machine")
		}
	}
	v, e := s.installChatGPT(true)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("Registered ChatGPT", v)
}
