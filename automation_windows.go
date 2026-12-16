package main

import (
	"context"
	_ "embed"
	"os"
	"os/exec"
	"strings"
	"time"
)

//go:embed clients/activate.ps1
var identifyClient string

//go:embed clients/happ.ps1
var importHapp string

//go:embed clients/sota.ps1
var fillSota string

//go:embed clients/submit.ps1
var submitSota string

// Data uses the anonymous standard input pipe. No global keyboard events,
// clipboard, credential-bearing shell commands or files are used by this helper.
func clientForm(path, kind, action, secret string) string {
	ctx, stop := context.WithTimeout(context.Background(), 95*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, nativePS(), "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", identifyClient+"\n"+action)
	cmd.Env = append(os.Environ(), "VPN_APP_PATH="+path, "VPN_APP_KIND="+kind)
	cmd.Stdin = strings.NewReader(secret + "\r\n")
	if secret == "http://127.0.0.1:39733/demo" || secret == "11111111-2222-4333-8444-555555555555" {
		if os.Getenv("GITHUB_ACTIONS") == "true" && os.Getenv("SMOKE_FORMS") == "1" {
			cmd.Stderr = os.Stderr
		}
	}
	out, e := cmd.Output()
	if e != nil {
		return "client-error"
	}
	return strings.TrimSpace(string(out))
}
