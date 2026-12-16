package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func nativeArch() (string, uint32, error) {
	var proc, machine uint16
	cpu := os.Getenv("PROCESSOR_ARCHITECTURE")
	if windows.IsWow64Process2(windows.CurrentProcess(), &proc, &machine) == nil {
		switch machine {
		case 0x8664:
			cpu = "AMD64"
		case 0xaa64:
			cpu = "ARM64"
		default:
			cpu = ""
		}
	}
	build := windows.RtlGetVersion().BuildNumber
	arch, e := pickArch(cpu, build)
	return arch, build, e
}

func regstr(root registry.Key, path, name string) string {
	k, e := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if e != nil {
		return ""
	}
	defer k.Close()
	s, _, _ := k.GetStringValue(name)
	return s
}

type app struct {
	label, guid, dir, exe string
	src                   asset
}

func programs(arch string) (app, app) {
	return app{"Happ", "{3e689cea-b2c3-401f-b42e-0fb22a105679}_is1", `FlyFrogLLC\Happ`, "Happ.exe", happ[arch]},
		app{"Sota Connect", "{FF501B11-A861-4E15-AE72-3AFA8C595B12}_is1", "SotaConnect", "SotaVPN.exe", sota}
}
func exists(f string) bool {
	s, e := os.Stat(f)
	return e == nil && s.Mode().IsRegular() && s.Size() > 0
}
func (a app) locate() string {
	dir := regstr(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\`+a.guid, "InstallLocation")
	root, _ := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	for _, base := range []string{dir, filepath.Join(root, a.dir)} {
		if !filepath.IsAbs(base) {
			continue
		}
		path := filepath.Join(base, a.exe)
		if exists(path) {
			return path
		}
	}
	return ""
}
func wide(s string) *uint16 { u, _ := windows.UTF16PtrFromString(s); return u }

type shellExecInfo struct {
	Size, Mask              uint32
	Hwnd                    uintptr
	Verb, File, Params, Dir *uint16
	Show                    int32
	Instance, IDList        uintptr
	Class                   *uint16
	Key                     uintptr
	Hotkey                  uint32
	Icon                    uintptr
	Process                 windows.Handle
}

var shellEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// Elevate the verified vendor installer only. Profiles and Store packages belong to
// the original signed-in user even if another account approves UAC.
func runSetup(path string, args ...string) (uint32, error) {
	si := shellExecInfo{Mask: 0x40 | 0x100 | 0x400, Verb: wide("runas"), File: wide(path), Dir: wide(filepath.Dir(path)), Params: wide(windows.ComposeCommandLine(args)), Show: 1}
	si.Size = uint32(unsafe.Sizeof(si))
	ok, _, e := shellEx.Call(uintptr(unsafe.Pointer(&si)))
	if ok == 0 || si.Process == 0 {
		return 0, e
	}
	defer windows.CloseHandle(si.Process)
	status, e := windows.WaitForSingleObject(si.Process, 15*60*1000)
	if e != nil {
		return 0, e
	}
	if status != 0 {
		return 0, errors.New("установщик не завершился за 15 минут. Проверьте окно Windows")
	}
	var code uint32
	err := windows.GetExitCodeProcess(si.Process, &code)
	return code, err
}

func launch(file string, args ...string) error {
	c := exec.Command(file, args...)
	c.Dir = filepath.Dir(file)
	if err := c.Start(); err != nil {
		if errors.Is(err, windows.ERROR_ELEVATION_REQUIRED) && len(args) == 0 {
			return windows.ShellExecute(0, wide("open"), wide(file), nil, wide(c.Dir), windows.SW_SHOWNORMAL)
		}
		return err
	}
	go c.Wait()
	return nil
}
func openStore() error {
	return windows.ShellExecute(0, wide("open"), wide("ms-windows-store://pdp/?ProductId="+productID), nil, nil, 1)
}
func nativePS() string {
	sys, _ := windows.GetSystemDirectory()
	return filepath.Join(sys, `WindowsPowerShell\v1.0\powershell.exe`)
}
func ps(script string, timeout time.Duration, env ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, nativePS(), "-NoLogo", "-NonInteractive", "-NoProfile", "-Command", script)
	cmd.Env = append(os.Environ(), env...)
	cmd.WaitDelay = 3 * time.Second
	b, e := cmd.Output()
	return strings.TrimSpace(string(b)), e
}
func gptVersion() string {
	out, e := ps(`$ErrorActionPreference='Stop'; $p=Get-AppxPackage -Name '`+packageName+`' | Where-Object { $_.Publisher -eq '`+publisher+`' -and $_.Status -eq 'Ok' } | Select-Object -First 1; if ($p){$p.Version.ToString()}`, 35*time.Second)
	if e == nil && validVersion.MatchString(out) {
		return out
	}
	return ""
}

var user32 = windows.NewLazySystemDLL("user32.dll")
var kernel = windows.NewLazySystemDLL("kernel32.dll")

func withClipboard(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// An owner window is required after EmptyClipboard, including under Windows Terminal.
	hwnd, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if hwnd == 0 {
		return errors.New("окно буфера недоступно")
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	for n := 0; n < 16; n++ {
		if ok, _, _ := user32.NewProc("OpenClipboard").Call(hwnd); ok != 0 {
			defer user32.NewProc("CloseClipboard").Call()
			return fn()
		}
		time.Sleep(60 * time.Millisecond)
	}
	return errors.New("буфер занят")
}
func setData(format uintptr, b []byte) error {
	h, _, _ := kernel.NewProc("GlobalAlloc").Call(0x42, uintptr(len(b)))
	if h == 0 {
		return errors.New("память буфера недоступна")
	}
	p, _, _ := kernel.NewProc("GlobalLock").Call(h)
	if p != 0 {
		// Use RtlMoveMemory so the Go runtime never owns the clipboard allocation.
		windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlMoveMemory").Call(p, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
		kernel.NewProc("GlobalUnlock").Call(h)
		if ok, _, _ := user32.NewProc("SetClipboardData").Call(format, h); ok != 0 {
			return nil
		}
	}
	kernel.NewProc("GlobalFree").Call(h)
	return errors.New("не удалось скопировать")
}

// A random private marker avoids relying on the sequence number, which changes
// when Windows synthesizes extra formats after CloseClipboard.
type clipMarker [16]byte

func markerFormat() uintptr {
	id, _, _ := user32.NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(wide("WindowsVPNSetup.Owner.1"))))
	return id
}
func putClip(value string) (clipMarker, error) {
	var marker clipMarker
	rand.Read(marker[:])
	err := withClipboard(func() error {
		v, e := syscall.UTF16FromString(value)
		if e != nil {
			return e
		}
		if ok, _, _ := user32.NewProc("EmptyClipboard").Call(); ok == 0 {
			return errors.New("ошибка буфера")
		}
		for _, fmtName := range []string{"CanIncludeInClipboardHistory", "CanUploadToCloudClipboard"} {
			id, _, _ := user32.NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(wide(fmtName))))
			if id == 0 || setData(id, make([]byte, 4)) != nil {
				return errors.New("не удалось отключить синхронизацию буфера")
			}
		}
		if id := markerFormat(); id == 0 || setData(id, marker[:]) != nil {
			return errors.New("метка буфера недоступна")
		}
		if e = setData(13, unsafe.Slice((*byte)(unsafe.Pointer(&v[0])), len(v)*2)); e != nil {
			return e
		}
		return nil
	})
	return marker, err
}
func clearClip(marker clipMarker) {
	if marker == (clipMarker{}) {
		return
	}
	_ = withClipboard(func() error {
		id := markerFormat()
		if id == 0 {
			return nil
		}
		h, _, _ := user32.NewProc("GetClipboardData").Call(id)
		if h == 0 {
			return nil
		}
		n, _, _ := kernel.NewProc("GlobalSize").Call(h)
		if n < uintptr(len(marker)) {
			return nil
		}
		p, _, _ := kernel.NewProc("GlobalLock").Call(h)
		if p == 0 {
			return nil
		}
		var current clipMarker
		windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&current[0])), p, uintptr(len(current)))
		kernel.NewProc("GlobalUnlock").Call(h)
		if current == marker {
			user32.NewProc("EmptyClipboard").Call()
		}
		return nil
	})
}

func tunnelPresent() bool {
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(i.Name)
		for _, id := range []string{"happ", "sota", "wintun", "tun2socks", "sing-box", "singbox", "xray", "wireguard", "kitten", "vpn"} {
			if strings.Contains(name, id) {
				if addrs, _ := i.Addrs(); len(addrs) > 0 {
					return true
				}
			}
		}
	}
	const path = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	k, e := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if e != nil {
		return false
	}
	defer k.Close()
	enabled, _, _ := k.GetIntegerValue("ProxyEnable")
	if enabled == 1 {
		proxy, _, _ := k.GetStringValue("ProxyServer")
		for _, item := range strings.Split(proxy, ";") {
			_, addr, found := strings.Cut(item, "=")
			if !found {
				addr = item
			}
			host, _, err := net.SplitHostPort(addr)
			if err == nil && (host == "localhost" || net.ParseIP(host).IsLoopback()) {
				c, e := net.DialTimeout("tcp", addr, time.Second)
				if e == nil {
					c.Close()
					return true
				}
			}
		}
	}
	return false
}

func winget() error {
	local, _ := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	path := filepath.Join(local, `Microsoft\WindowsApps\winget.exe`)
	if _, e := os.Lstat(path); e != nil {
		return fmt.Errorf("WinGet недоступен")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, path, "install", "--id", productID, "--exact", "--source", "msstore", "--silent", "--disable-interactivity", "--accept-source-agreements", "--accept-package-agreements")
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}
