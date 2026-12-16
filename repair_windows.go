//go:build repair && !oneclick

package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"time"
)

func main() {
	fmt.Println("  ChatGPT для Windows")
	fmt.Println("  Проверка запуска без сброса данных и изменения VPN.")
	if windows.RtlGetVersion().BuildNumber < 19041 {
		fmt.Println("  Нужна Windows 10 от сборки 19041 или Windows 11.")
	} else if openChatGPT(true) {
		time.Sleep(2 * time.Second)
		return
	}
	time.Sleep(90 * time.Second)
	os.Exit(1)
}
