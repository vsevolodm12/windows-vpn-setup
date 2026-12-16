package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

type installation struct {
	arch, dir, logs string
	source          *zip.Reader
	reboot          bool
	failed          bool
}

type showProgress struct {
	n, limit int64
	next     time.Time
}

func (p *showProgress) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if time.Now().After(p.next) {
		fmt.Printf("\r    %d МБ", p.n>>20)
		if p.limit > 0 {
			fmt.Printf(" / %d МБ", p.limit>>20)
		}
		p.next = time.Now().Add(time.Second)
	}
	return len(b), nil
}
func download(url string, limit int64, save func(io.Reader) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	client := &http.Client{CheckRedirect: func(r *http.Request, prev []*http.Request) error {
		if r.URL.Scheme != "https" || len(prev) >= 8 {
			return errors.New("небезопасное перенаправление")
		}
		return nil
	}}
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return e
	}
	req.Header.Set("User-Agent", "WindowsSetup/2026.12")
	resp, e := client.Do(req)
	if e != nil {
		return errors.New("сервер недоступен. Проверьте подключение")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > limit {
		return errors.New("неожиданный размер загрузки")
	}
	p := &showProgress{limit: resp.ContentLength}
	e = save(io.TeeReader(io.LimitReader(resp.Body, limit+1), p))
	fmt.Println()
	if e != nil {
		return e
	}
	if p.n > limit || (resp.ContentLength > 0 && resp.ContentLength != p.n) {
		return errors.New("файл загружен не полностью")
	}
	return nil
}
func (s *installation) prepare(a asset) (string, error) {
	if s.source != nil {
		f, e := s.source.Open(a.Name)
		if e != nil {
			return "", e
		}
		defer f.Close()
		return writeVerified(s.dir, a, f)
	}
	fmt.Println("    Скачиваю", a.Name)
	var file string
	e := download(a.URL, 256<<20, func(r io.Reader) error {
		var err error
		file, err = writeVerified(s.dir, a, r)
		return err
	})
	return file, e
}

func (s *installation) install(a asset, logname string) error {
	file, e := s.prepare(a)
	if e != nil {
		return e
	}
	log := filepath.Join(s.logs, logname+".log")
	args := []string{"/SP-", "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/RESTARTEXITCODE=3010", "/NOFORCECLOSEAPPLICATIONS", "/LOG=" + log}
	if a == vc {
		args = []string{"/install", "/quiet", "/norestart", "/log", log}
	}
	code, e := runSetup(file, args...)
	if errors.Is(e, windows.ERROR_CANCELLED) {
		return errors.New("Windows не получила разрешение на установку")
	}
	if e != nil {
		return e
	}
	reboot, ok := checkExit(code, a == vc)
	s.reboot = s.reboot || reboot
	if !ok {
		return fmt.Errorf("код %d, журнал %s", code, log)
	}
	fmt.Printf("    Установщик завершился с кодом %d.\n", code)
	return nil
}
func (s *installation) ensure(a app) string {
	path := a.locate()
	if path == "" {
		fmt.Println("    Установка", a.label)
		if e := s.install(a.src, a.label); e != nil {
			s.failed = true
			fmt.Println("    Ошибка", a.label, "—", e)
			return ""
		}
		path = a.locate()
		if path == "" {
			s.failed = true
			fmt.Println("    Не найден", a.exe, "после установки. Проверьте журнал.")
			return ""
		}
	} else {
		fmt.Println("    Уже установлено. Настройки сохранятся.")
	}
	fmt.Printf("    %s  ·  %s\n", a.label, path)
	return path
}

func (s *installation) directChatGPT() (string, error) {
	file := filepath.Join(s.dir, "ChatGPT.msix")
	fmt.Println("    Проверяю последнюю сборку ChatGPT у OpenAI.")
	var version string
	e := download(msBase+s.arch+".msix", maxPackage, func(r io.Reader) error {
		f, e := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if e != nil {
			return e
		}
		defer f.Close()
		n, e := io.Copy(f, r)
		if e != nil {
			return e
		}
		version, e = validateMSIX(f, n, s.arch)
		return e
	})
	if e != nil {
		return "", e
	}
	fmt.Println("    Пакет OpenAI", version)
	if gptVersion() == version {
		return version, nil
	}
	if !exists(nativePS()) {
		e = windows.ShellExecute(0, wide("open"), wide(file), nil, nil, 1)
		if e != nil {
			return "", e
		}
		fmt.Println("    Нажмите «Установить» в окне Windows. Дождитесь окончания установки.")
		ask("    Нажмите Enter, когда установка завершится. ")
		return "", errors.New("нет Windows PowerShell для проверки регистрации пакета")
	}
	_, e = ps(`$ErrorActionPreference='Stop'; Add-AppxPackage -Path $env:SETUP_OPENAI_MSIX -ErrorAction Stop`, 8*time.Minute, "SETUP_OPENAI_MSIX="+file)
	now := gptVersion()
	if now == version || newer(now, version) {
		return now, nil
	}
	if e != nil {
		return "", fmt.Errorf("Windows не приняла MSIX (%w). Проверьте доступ к Store или закройте ChatGPT и повторите", e)
	}
	return "", errors.New("Windows не подтвердила регистрацию новой версии")
}
func (s *installation) chatGPT() bool {
	fmt.Println("\n[4/4] ChatGPT  ·  последняя версия для Windows")
	if e := winget(); e == nil {
		if v := gptVersion(); v != "" {
			fmt.Println("    Установлено и проверено. ChatGPT", v)
			return true
		}
	} else {
		fmt.Println("    Microsoft Store через WinGet —", e)
	}
	v, e := s.directChatGPT()
	if e == nil && v != "" {
		fmt.Println("    Установлено и проверено. ChatGPT", v)
		return true
	}
	fmt.Println("    Не удалось подтвердить обновление.", e)
	if current := gptVersion(); current != "" {
		fmt.Println("    Уже стоит версия", current)
	}
	if openStore() == nil {
		fmt.Println("    Открыл страницу ChatGPT. Нажмите «Получить» или «Обновить».")
		ask("    После завершения нажмите Enter. ")
		if v := gptVersion(); v != "" {
			fmt.Println("    В Windows зарегистрирована версия", v, ". Актуальность проверьте в Store.")
		}
	}
	fmt.Println("    Ручная загрузка  https://apps.microsoft.com/detail/" + strings.ToLower(productID))
	return false
}
