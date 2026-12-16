package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

//go:embed open-chatgpt.ps1
var chatScript string

var chatCode = regexp.MustCompile("^(start|register|direct|failure|error|event)=(0x[0-9A-Fa-f]{8}|win32-[0-9]+|[0-9]+)$")

// Accept only machine-readable results. Do not copy application logs,
// window titles or paths (which may contain private information).
func checkChatWindow() (string, string) {
	output, err := ps(chatScript, 100*time.Second)
	build := windows.RtlGetVersion().BuildNumber
	if err != nil {
		return "system", fmt.Sprintf("Windows %d\r\nPowerShell unavailable or timeout", build)
	}
	return parseLaunch(output, build)
}

func parseLaunch(output string, build uint32) (string, string) {
	state := "no-window"
	details := []string{fmt.Sprintf("Windows %d", build)}
	for _, line := range strings.Fields(output) {
		switch line {
		case "open=start", "open=direct", "open=register", "open=existing":
			return "open", line
		case "missing", "no-path", "missing-exe", "background", "stopped", "registered":
			details = append(details, line)
			if line != "registered" {
				state = line
			}
		default:
			if chatCode.MatchString(line) || (strings.HasPrefix(line, "version=") && validVersion.MatchString(strings.TrimPrefix(line, "version="))) {
				details = append(details, line)
			}
		}
	}
	return state, strings.Join(details, "\r\n")
}

func saveDiagnostic(details string) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0)
	if err != nil {
		return
	}
	f, err := os.CreateTemp(dir, "ChatGPT-*.txt")
	if err != nil {
		return
	}
	_, err = f.WriteString(details + "\r\n")
	closeErr := f.Close()
	if err == nil && closeErr == nil {
		fmt.Println("  На рабочем столе сохранён отчёт", filepath.Base(f.Name()))
	}
}

func openChatGPT(allowStore bool) bool {
	fmt.Println("  Открываю ChatGPT и проверяю, что окно отвечает.")
	state, details := checkChatWindow()
	if state == "open" {
		fmt.Println("  Окно ChatGPT открылось и отвечает.")
		return true
	}
	if allowStore && (state == "missing" || state == "missing-exe" || state == "no-path" || state == "stopped") && tunnelPresent() {
		fmt.Println("  Проверяю обновление через Microsoft Store.")
		if winget() == nil {
			var next string
			state, next = checkChatWindow()
			if state == "open" {
				fmt.Println("  Окно ChatGPT открылось и отвечает.")
				return true
			}
			details += "\r\nStore\r\n" + next
		}
	}
	fmt.Println("  Не удалось подтвердить запуск ChatGPT.")
	fmt.Println(details)
	saveDiagnostic(details)
	switch state {
	case "background":
		fmt.Println("  ChatGPT работает в фоне, но окно не отвечает. Сохраните работу и перезагрузите Windows.")
	case "system":
		fmt.Println("  Не удалось завершить проверку через Windows PowerShell.")
	default:
		if openStore() == nil {
			fmt.Println("  В Microsoft Store нажмите «Обновить», «Установить» или «Открыть».")
		} else {
			fmt.Println("  Откройте ChatGPT в Microsoft Store. Номер приложения", productID)
		}
	}
	return false
}
