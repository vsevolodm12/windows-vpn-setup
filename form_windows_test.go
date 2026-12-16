package main

import (
	_ "embed"
	"os"
	"os/exec"
	"testing"
	"time"
)

//go:embed tests/controls.ps1
var snapshotScript string

func TestFreshForms(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("SMOKE_FORMS") != "1" {
		t.Skip("requires disposable Windows runner")
	}
	h, s := programs("x64")
	if h.locate() == "" || s.locate() == "" {
		t.Fatal("clients missing")
	}
	server := exec.Command("python", "tests/local_fixture.py")
	if e := server.Start(); e != nil {
		t.Fatal(e)
	}
	defer server.Process.Kill()
	// Never submit an account to the sign-in endpoint. Only check the field in the real client.
	v := clientForm(s.locate(), "sota", fillSota+"\nreturn 'filled'\n", sample().Sota)
	t.Log("Sota automation", v)
	if v != "filled" {
		t.Error("Sota input")
	}
	v = clientForm(h.locate(), "happ", importHapp, "http://127.0.0.1:39733/demo")
	t.Log("Happ automation", v)
	if v != "imported" {
		t.Error("Happ import")
		return
	}
	if !exists("imported.ok") {
		t.Fatal("fixture not reached")
	}
	if e := launch(h.locate(), "happ://connect"); e != nil {
		t.Fatal(e)
	}
	defer func() { launch(h.locate(), "happ://disconnect"); time.Sleep(4 * time.Second) }()
	for i := 0; i < 30 && !tunnelPresent(); i++ {
		time.Sleep(time.Second)
	}
	if !tunnelPresent() {
		t.Error("no active tunnel")
	} else {
		t.Log("Windows tunnel active")
	}
	if e := exec.Command(nativePS(), "-NoProfile", "-NonInteractive", "-Command", "& {"+"$env:PSModulePath=$PSHOME+'\\Modules';"+snapshotScript+"}").Run(); e != nil {
		t.Error("screenshots", e)
	}
}
