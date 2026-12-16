package main

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const productID = "9PLM9XGG6VKS"
const publisher = "CN=50BDFD77-8903-4850-9FFE-6E8522F64D5B"
const packageName = "OpenAI.Codex"
const msBase = "https://persistent.oaistatic.com/codex-app-prod/ChatGPT-"
const vaultName = "Profiles.dat"
const offlineMarker = "Windows-VPN-Setup/1"
const maxPackage = 2 << 30

type profile struct {
	URL      string `json:"url"`
	Verified bool   `json:"verified"`
	Warsaw   bool   `json:"warsaw"`
}
type credentials struct {
	Sota string    `json:"sota"`
	Happ []profile `json:"happ"`
}

var uuid = regexp.MustCompile("(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$")

func (k credentials) valid() bool {
	if !uuid.MatchString(k.Sota) || len(k.Happ) == 0 || len(k.Happ) > 40 {
		return false
	}
	seen := map[string]bool{}
	for _, p := range k.Happ {
		u, err := url.Parse(p.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(p.URL) > 2048 || strings.ContainsAny(p.URL, " \t\r\n\"\\") || seen[p.URL] {
			return false
		}
		seen[p.URL] = true
	}
	return true
}

var errVault = errors.New("неверный код или повреждённый пакет")

func unlock(data []byte, code string) (credentials, error) {
	var empty credentials
	code = strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(code))
	if len(data) < 4+16+12+16 || len(data) > 65536 || string(data[:4]) != "VPN1" || len(code) != 20 {
		return empty, errVault
	}
	key, err := pbkdf2.Key(sha256.New, code, data[4:20], 600000, 32)
	if err != nil {
		return empty, errVault
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return empty, errVault
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return empty, errVault
	}
	plain, err := aead.Open(nil, data[20:32], data[32:], data[:20])
	if err != nil {
		return empty, errVault
	}
	defer clear(plain)
	var out credentials
	if json.Unmarshal(plain, &out) != nil || !out.valid() {
		return empty, errVault
	}
	return out, nil
}

type asset struct {
	Name, Hash, URL string
}

var vc = asset{"vc_redist.x64.exe", "7aca0477c32519e54d888102ecf02495c8c05f83d61858a73bf75958ddc29835", "https://download.visualstudio.microsoft.com/download/pr/c5d455ba-0384-409f-a5c4-c8faba4b0205/7ACA0477C32519E54D888102ECF02495C8C05F83D61858A73BF75958DDC29835/VC_redist.x64.exe"}
var sota = asset{"sota-connect-windows-x64-setup.exe", "f7b49f6eeb090bc3b8db2865440685633bf26d23bcb6802fa7169e25b1310ab0", "https://github.com/sotavpn/sotavpn-app/releases/download/v1.9.8/sota-connect-windows-x64-setup.exe"}
var happ = map[string]asset{
	"x64":   {"setup-Happ.x64.exe", "60d8a3139d58231d4450156df4b4fc8f89dc218da0befefab55fac62ffa7ec8d", "https://github.com/Happ-proxy/happ-desktop/releases/download/4.8.17/setup-Happ.x64.exe"},
	"arm64": {"setup-Happ.arm64.exe", "5d749f3b502b439e10bc843d4474c5d9aca88970e0b3c2a20b1c6bda4ea718c3", "https://github.com/Happ-proxy/happ-desktop/releases/download/4.8.17/setup-Happ.arm64.exe"},
}

func pickArch(cpu string, build uint32) (string, error) {
	switch strings.ToUpper(cpu) {
	case "AMD64":
		if build >= 17763 {
			return "x64", nil
		}
	case "ARM64":
		if build >= 22000 {
			return "arm64", nil
		}
	}
	return "", errors.New("нужна Windows 10 x64 (от 1809) или Windows 11 x64/ARM64")
}
func checkExit(code uint32, runtime bool) (restart, ok bool) {
	return code == 3010, code == 0 || code == 3010 || (runtime && (code == 1638 || code == 0x80070666))
}
func vault(z *zip.Reader) ([]byte, error) {
	f, err := z.Open(vaultName)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 65537))
	if err == nil && (len(b) > 65536 || len(b) < 48) {
		err = errVault
	}
	return b, err
}

// Never execute an unverified download, stale cache entry or arbitrary ZIP member.
func writeVerified(dir string, a asset, r io.Reader) (string, error) {
	path := filepath.Join(dir, a.Name)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, hash), io.LimitReader(r, 256<<20))
	cerr := out.Close()
	if err != nil || cerr != nil || hex.EncodeToString(hash.Sum(nil)) != a.Hash {
		os.Remove(path)
		return "", fmt.Errorf("%s: ошибка чтения или SHA-256 не совпадает. Запуск отменён", a.Name)
	}
	return path, nil
}

type identity struct {
	Name         string `xml:"Name,attr"`
	Publisher    string `xml:"Publisher,attr"`
	Architecture string `xml:"ProcessorArchitecture,attr"`
	Version      string `xml:"Version,attr"`
}

func validateMSIX(r io.ReaderAt, n int64, arch string) (string, error) {
	z, err := zip.NewReader(r, n)
	if err != nil {
		return "", err
	}
	var id identity
	signed, found := false, false
	for _, f := range z.File {
		if f.Name == "AppxSignature.p7x" && f.UncompressedSize64 > 0 {
			signed = true
		}
		if strings.EqualFold(f.Name, "AppxManifest.xml") {
			if found || f.UncompressedSize64 > 2<<20 {
				return "", errors.New("некорректный манифест")
			}
			found = true
			file, e := f.Open()
			if e != nil {
				return "", e
			}
			b, e := io.ReadAll(io.LimitReader(file, (2<<20)+1))
			file.Close()
			if e != nil {
				return "", e
			}
			var m struct {
				ID identity `xml:"Identity"`
			}
			if err = xml.Unmarshal(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), &m); err != nil {
				return "", err
			}
			id = m.ID
		}
	}
	if !signed || id.Name != packageName || !strings.EqualFold(id.Publisher, publisher) || id.Architecture != arch || id.Version == "" {
		return "", errors.New("неверный пакет ChatGPT")
	}
	// Windows AppX deployment verifies the cryptographic signature at install time.
	return id.Version, nil
}

var validVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+){3}$`)

func newer(a, b string) bool {
	if !validVersion.MatchString(a) || !validVersion.MatchString(b) {
		return false
	}
	var va, vb [4]uint32
	if n, _ := fmt.Sscanf(a, "%d.%d.%d.%d", &va[0], &va[1], &va[2], &va[3]); n != 4 {
		return false
	}
	if n, _ := fmt.Sscanf(b, "%d.%d.%d.%d", &vb[0], &vb[1], &vb[2], &vb[3]); n != 4 {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}
