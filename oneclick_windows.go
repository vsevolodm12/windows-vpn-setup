//go:build oneclick

package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// Only the vendor installation stage runs elevated. The login form, Happ
// subscription and MSIX registration stay in the original Windows user session.
func installClients(z *zip.Reader, arch string) int {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return 1
	}
	temp, e := os.MkdirTemp("", "VPN-Install-")
	if e != nil {
		return 1
	}
	defer os.RemoveAll(temp)
	local, e := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if e != nil {
		return 1
	}
	logs := filepath.Join(local, "VPN-Setup", "Logs", time.Now().Format("20060102-150405"))
	if os.MkdirAll(logs, 0700) != nil {
		return 1
	}
	s := installation{dir: temp, arch: arch, source: z, logs: logs}
	h, so := programs(arch)
	fmt.Println("  Установка Microsoft Visual C++, Happ и Sota Connect")
	if e := s.install(vc, "Runtime"); e != nil {
		fmt.Println("  Visual C++ —", e)
		s.failed = true
	}
	s.ensure(h)
	s.ensure(so)
	if s.failed {
		return 1
	}
	if s.reboot {
		return 3010
	}
	return 0
}

func ensureClients(path string, z *zip.Reader, arch string) bool {
	h, so := programs(arch)
	if h.locate() != "" && so.locate() != "" {
		return true
	}
	var rc uint32
	if windows.GetCurrentProcessToken().IsElevated() {
		rc = uint32(installClients(z, arch))
	} else {
		fmt.Println("  Подтвердите системный запрос Windows на установку.")
		var e error
		rc, e = runSetup(path, "--install-clients")
		if e != nil {
			fmt.Println("  Windows не запустила установку.", e)
			return false
		}
	}
	if rc == 3010 {
		fmt.Println("  Windows запросила перезагрузку. Если клиент не откроется, перезагрузите компьютер.")
	}
	if rc != 0 && rc != 3010 {
		fmt.Println("  Ошибка установки компонентов. Проверьте журналы VPN-Setup в LocalAppData.")
		return false
	}
	return h.locate() != "" && so.locate() != ""
}

func heading(arch string) {
	fmt.Println()
	fmt.Println("  Happ   +   Sota Connect   +   ChatGPT")
	fmt.Println("  Автоматическая установка для Windows", arch)
	fmt.Println()
	fmt.Println("  1/4   Устанавливаю VPN-клиенты из комплекта.")
}
func autonomous() int {
	arch, build, e := nativeArch()
	if e != nil {
		fmt.Println(e)
		return 1
	}
	path, e := os.Executable()
	if e != nil {
		return 1
	}
	z, e := zip.OpenReader(path)
	if e != nil {
		fmt.Println("  Файл скопирован не полностью.")
		return 1
	}
	defer z.Close()
	if z.Comment != personalMarker {
		fmt.Println("  Неверный формат установщика.")
		return 1
	}
	if len(os.Args) == 2 && os.Args[1] == "--install-clients" {
		return installClients(&z.Reader, arch)
	}
	raw, e := vault(&z.Reader)
	if e != nil {
		fmt.Println("  Повреждён комплект профилей.")
		return 1
	}
	keys, e := personalProfiles(raw)
	clear(raw)
	if e != nil {
		fmt.Println(e)
		return 1
	}
	heading(arch)
	clientsOK := ensureClients(path, &z.Reader, arch)
	h, so := programs(arch)
	hp, sp := h.locate(), so.locate()
	if hp == "" && sp == "" {
		fmt.Println("  Windows не установила VPN-клиенты.")
		return 1
	}
	fmt.Println("  2/4   Добавляю GruVPN в Happ и заполняю ключ Sota.")
	confirmed := false
	if hp != "" {
		result := clientForm(hp, "happ", importHapp, keys.Happ[0].URL)
		confirmed = result == "imported" || result == "known"
		if confirmed {
			fmt.Println("        Happ получил подписку GruVPN.")
			if !tunnelPresent() {
				if e := launch(hp, "happ://connect"); e != nil {
					fmt.Println("        Проверьте подключение в Happ.")
				}
			}
		} else {
			fmt.Println("        Не удалось подтвердить импорт GruVPN. Проверьте окно Happ.")
			if result != "untrusted" {
				fmt.Println("        Ссылка GruVPN для повторного импорта:", keys.Happ[0].URL)
			}
		}
	}
	sotaOK := false
	if sp != "" {
		state := clientForm(sp, "sota", fillSota+"\n"+submitSota, keys.Sota)
		switch state {
		case "submitted":
			fmt.Println("        Ключ отправлен в Sota Connect.")
			sotaOK = true
		case "no-login-form":
			fmt.Println("        Sota не показала форму входа. Текущий аккаунт сохранён.")
		case "untrusted":
			fmt.Println("        Windows не подтвердила подпись клиента Sota. Ключ не передан.")
		default:
			fmt.Println("        Проверьте вход в Sota Connect. Если поле осталось пустым, ключ для входа:")
			fmt.Println("       ", keys.Sota)
		}
	}
	if build < 19041 {
		fmt.Println("  Для ChatGPT нужна Windows 10 от сборки 19041 или Windows 11.")
		return 1
	}
	fmt.Println("  3/4   Проверяю подключение VPN.")
	if !tunnelPresent() {
		fmt.Println("        Если Windows запросит разрешение на VPN, подтвердите его.")
	}
	ready := false
	for i := 0; i < 90; i++ {
		if tunnelPresent() {
			time.Sleep(2 * time.Second)
			if tunnelPresent() {
				ready = true
				break
			}
		}
		if i == 12 {
			fmt.Println("        Жду VPN. При необходимости включите подключение в Happ или Sota.")
		}
		time.Sleep(2 * time.Second)
	}
	if !ready {
		fmt.Println("  VPN не подключён. Загрузка ChatGPT отложена.")
		return 2
	}
	fmt.Println("  4/4   VPN подключён. Устанавливаю последнюю версию ChatGPT.")
	dir, e := os.MkdirTemp("", "ChatGPT-Setup-")
	if e != nil {
		return 1
	}
	defer os.RemoveAll(dir)
	s := installation{arch: arch, dir: dir}
	v, err := s.directChatGPT()
	if err != nil {
		fmt.Println("        Прямая установка недоступна. Проверяю Microsoft Store.")
		if !tunnelPresent() || !s.chatGPT() {
			return 1
		}
	} else {
		fmt.Println("        ChatGPT установлен и проверен.", v)
	}
	if !clientsOK || !confirmed || !sotaOK {
		fmt.Println("  Проверьте сообщения о клиентах VPN выше.")
		return 1
	}
	fmt.Println("  Готово. Для входа в ChatGPT используйте свою учётную запись.")
	return 0
}
func main() {
	code := autonomous()
	if len(os.Args) == 1 {
		if code != 0 {
			time.Sleep(100 * time.Second)
		} else {
			time.Sleep(10 * time.Second)
		}
	}
	os.Exit(code)
}
