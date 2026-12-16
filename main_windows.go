//go:build !oneclick && !repair

package main

import (
	"archive/zip"
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/term"
)

var flavor = "online"
var keyboard = bufio.NewReader(os.Stdin)

func ask(msg string) string {
	fmt.Print(msg)
	line, e := keyboard.ReadString('\n')
	if e != nil && line == "" {
		return "0"
	}
	return strings.TrimSpace(line)
}

func showHeader(arch string, build uint32, offline, hasKeys bool) {
	fmt.Println()
	fmt.Println("  Happ   +   Sota Connect   +   ChatGPT")
	fmt.Printf("  Windows %d  ·  %s\n\n", build, arch)
	if offline {
		fmt.Println("  Оба VPN-клиента и Microsoft Visual C++ уже в файле.")
	} else {
		fmt.Println("  Для установки VPN потребуется доступ к серверам загрузки.")
	}
	if hasKeys {
		fmt.Println("  Личные ключи зашифрованы. Код нужен один раз за запуск.")
	} else {
		fmt.Println("  Общая версия без личных ключей. Для переноса используйте личный файл.")
	}
	fmt.Println("  ChatGPT начнёт скачиваться после подтверждения подключения VPN.")
	fmt.Println()
	fmt.Println("  Enter    Установить программы и настроить VPN")
	if hasKeys {
		fmt.Println("  1        Только открыть ключи")
	}
	fmt.Println("  2        Только установить или обновить ChatGPT")
	fmt.Println("  0        Выйти")
	fmt.Println()
}

func openKeys(data []byte) *credentials {
	for {
		fmt.Print("  Введите код из 20 цифр и нажмите Enter. Ввод скрыт.\n  Пустой ввод пропустит ключи. Код > ")
		code, e := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if e != nil {
			fmt.Println("  Нужна обычная консоль Windows. Запустите файл двойным щелчком.")
			return nil
		}
		if len(code) == 0 {
			return nil
		}
		k, e := unlock(data, string(code))
		clear(code)
		if e == nil {
			return &k
		}
		fmt.Println(" ", e)
	}
}
func profileName(i int, p profile) string {
	name := fmt.Sprintf("Happ %d", i+1)
	if p.Warsaw {
		name += " · Варшава"
	}
	if !p.Verified {
		name += " · резерв, не ответила при проверке"
	}
	return name
}

var lastCopy clipMarker

func copyKey(value string) {
	seq, e := putClip(value)
	if e != nil {
		fmt.Println("  Автокопирование недоступно. Скопируйте вручную из пункта «Показать всё».")
		return
	}
	lastCopy = seq
	time.AfterFunc(3*time.Minute, func() { clearClip(seq) })
	fmt.Println("  Скопировано на 3 минуты или до выхода. Для вставки нажмите Ctrl+V.")
}
func keyMenu(k *credentials) {
	if k == nil {
		return
	}
	for {
		fmt.Println("\n  Выберите, что скопировать")
		fmt.Println("  1   Sota Connect")
		for i, p := range k.Happ {
			fmt.Printf("  %-3d %s\n", i+2, profileName(i, p))
		}
		fmt.Println("  +   Показать всё на экране")
		fmt.Println("  0   Закрыть меню")
		a := ask("  > ")
		if a == "" || a == "0" {
			return
		}
		if a == "+" {
			fmt.Println("\n  Ключи видны на экране. Не пересылайте снимки этого окна.")
			fmt.Printf("\n  Sota Connect\n%s\n", k.Sota)
			for i, p := range k.Happ {
				fmt.Printf("\n  %s\n%s\n", profileName(i, p), p.URL)
			}
			continue
		}
		n, e := strconv.Atoi(a)
		if e == nil && n == 1 {
			copyKey(k.Sota)
		}
		if e == nil && n >= 2 && n <= len(k.Happ)+1 {
			copyKey(k.Happ[n-2].URL)
		}
	}
}
func startApps(h, so string, k *credentials) bool {
	ok := true
	if h != "" {
		if launch(h) != nil {
			fmt.Println("  Не удалось запустить Happ. Откройте через «Пуск».")
			ok = false
		} else if k != nil {
			fmt.Println("  При первом старте подтвердите запросы Happ. Примите добавление подписок.")
			time.Sleep(4 * time.Second)
			sent := 0
			for _, p := range k.Happ {
				if !p.Verified {
					continue
				}
				// Pass exactly one URI to the installed handler, never through cmd.exe.
				if e := launch(h, "happ://add/"+p.URL); e == nil {
					sent++
				} else {
					ok = false
				}
				time.Sleep(1800 * time.Millisecond)
			}
			fmt.Printf("  Запросов на импорт в Happ — %d. Проверьте список в приложении.\n", sent)
			fmt.Println("  Для ручного импорта выберите «+» → «Из буфера обмена».")
		}
	}
	if so != "" {
		fmt.Println("\n  Sota Connect")
		if k != nil {
			copyKey(k.Sota)
			fmt.Println("  Вставьте в поле ключа и нажмите «Подтвердить».")
		}
		if launch(so) != nil {
			fmt.Println("  Не удалось запустить Sota. Откройте через «Пуск».")
			ok = false
		}
	}
	return ok
}
func confirmVPN(k *credentials) bool {
	fmt.Println("\n  Включите один VPN — Sota или Happ. Дождитесь статуса «Подключено».")
	for {
		fmt.Print("  Enter — проверить подключение")
		if k != nil {
			fmt.Print("    1 — открыть ключи")
		}
		a := ask("    0 — пропустить ChatGPT\n  > ")
		if a == "0" {
			return false
		}
		if a == "1" {
			keyMenu(k)
			continue
		}
		if a != "" {
			continue
		}
		if tunnelPresent() {
			fmt.Println("  Обнаружен активный сетевой интерфейс VPN или локальный прокси.")
			return true
		}
		fmt.Println("  Windows не показала известный интерфейс VPN. Проверьте статус в приложении.")
		if ask("  Если VPN уже подключён, введите 2. Enter — проверить ещё раз.\n  > ") == "2" {
			return true
		}
	}
}
func waitExit(k *credentials) {
	for {
		if k == nil {
			ask("\n  Нажмите Enter для выхода. ")
			return
		}
		a := ask("\n  1 — открыть ключи    Enter — выйти\n  > ")
		if a != "1" {
			return
		}
		keyMenu(k)
	}
}

func readSource() (src *zip.ReadCloser, data []byte, err error) {
	if flavor == "offline" {
		path, e := os.Executable()
		if e != nil {
			return nil, nil, e
		}
		src, e = zip.OpenReader(path)
		if e != nil || src.Comment != offlineMarker {
			if src != nil {
				src.Close()
			}
			return nil, nil, errors.New("не удалось открыть личный пакет. Скопируйте его целиком ещё раз")
		}
		data, e = vault(&src.Reader)
		if e != nil {
			src.Close()
			return nil, nil, e
		}
		return src, data, nil
	}
	if len(os.Args) == 3 && os.Args[1] == "--profiles" {
		data, err = base64.RawURLEncoding.DecodeString(os.Args[2])
		if err != nil || len(data) < 48 || len(data) > 65536 {
			return nil, nil, errVault
		}
	} else if len(os.Args) != 1 {
		return nil, nil, errors.New("неизвестные параметры")
	}
	return nil, data, nil
}
func execute() int {
	defer func() { clearClip(lastCopy) }()
	arch, build, e := nativeArch()
	if e != nil {
		fmt.Println(e)
		waitExit(nil)
		return 1
	}
	src, data, e := readSource()
	if e != nil {
		fmt.Println(e)
		waitExit(nil)
		return 1
	}
	if src != nil {
		defer src.Close()
	}
	showHeader(arch, build, src != nil, len(data) > 0)
	mode := ask("  > ")
	if mode == "0" {
		return 0
	}
	if mode != "" && mode != "1" && mode != "2" {
		fmt.Println("  Неизвестный выбор.")
		waitExit(nil)
		return 1
	}
	var k *credentials
	if data != nil && mode != "2" {
		k = openKeys(data)
	}
	if mode == "1" {
		if k == nil {
			fmt.Println("  Ключи не открыты.")
			waitExit(nil)
			return 1
		}
		keyMenu(k)
		return 0
	}
	defer waitExit(k)
	tmp, e := os.MkdirTemp("", "VPN-Setup-")
	if e != nil {
		fmt.Println("  Не удалось создать временную папку.", e)
		return 1
	}
	defer os.RemoveAll(tmp)
	s := installation{dir: tmp, arch: arch}
	if src != nil {
		s.source = &src.Reader
	}
	if mode != "2" {
		local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
		if err != nil {
			fmt.Println(err)
			return 1
		}
		s.logs = filepath.Join(local, "VPN-Setup", "Logs", time.Now().Format("20060102-150405"))
		if err = os.MkdirAll(s.logs, 0700); err != nil {
			fmt.Println(err)
			return 1
		}
		fmt.Println("\n  Журналы установщиков —", s.logs)
		h, so := programs(arch)
		fmt.Println("\n[1/4] Microsoft Visual C++")
		if h.locate() == "" || so.locate() == "" {
			if e = s.install(vc, "Runtime"); e != nil {
				s.failed = true
				fmt.Println("    Ошибка компонента Microsoft —", e)
			}
		} else {
			fmt.Println("    Оба клиента уже установлены.")
		}
		fmt.Println("\n[2/4] Happ и Sota Connect")
		hp := s.ensure(h)
		sp := s.ensure(so)
		fmt.Println("\n[3/4] Профили VPN")
		if s.reboot {
			fmt.Println("  Windows запросила перезагрузку. После неё запустите файл повторно.")
		}
		if data != nil && k == nil {
			fmt.Println("  Пропущен перенос личных ключей.")
			s.failed = true
		}
		if !startApps(hp, sp, k) {
			s.failed = true
		}
	}
	if build < 19041 {
		fmt.Println("  Для нового ChatGPT обновите Windows до сборки 19041 или выше.")
		return 1
	}
	if !confirmVPN(k) {
		fmt.Println("  Установка ChatGPT отложена. При повторном запуске выберите 2.")
		return 2
	}
	if !s.chatGPT() {
		s.failed = true
	}
	if s.failed {
		fmt.Println("\n  Не все шаги завершены. Проверьте сообщения выше.")
		return 1
	}
	if s.reboot {
		fmt.Println("\n  Для завершения потребуется перезагрузка.")
		return 3010
	}
	fmt.Println("\n  Установка программ проверена. В ChatGPT войдите в свой аккаунт.")
	return 0
}
func main() { os.Exit(execute()) }
