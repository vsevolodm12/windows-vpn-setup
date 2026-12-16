package main

import (
	"archive/zip"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"os"
	"testing"
)

func TestOneClickBundle(t *testing.T) {
	c := sample()
	plain, _ := json.Marshal(c)
	envelope := append([]byte("VPN2"), make([]byte, 44)...)
	block, _ := aes.NewCipher(envelope[4:36])
	a, _ := cipher.NewGCM(block)
	raw := a.Seal(envelope, envelope[36:48], plain, envelope[:4])
	found, e := personalProfiles(raw)
	if e != nil || len(found.Happ) != 1 || found.Sota != c.Sota {
		t.Fatal("failed automatic profile load")
	}
	raw[len(raw)-1] ^= 1
	if _, e = personalProfiles(raw); e == nil {
		t.Fatal("corrupt envelope accepted")
	}
	c.Happ = append(c.Happ, profile{URL: "https://other.invalid/demo", Verified: true})
	plain, _ = json.Marshal(c)
	if _, e = personalProfiles(a.Seal(envelope, envelope[36:48], plain, envelope[:4])); e == nil {
		t.Fatal("accepted multiple profiles")
	}
}
func TestFinalFile(t *testing.T) {
	file := os.Getenv("CHECK_ONECLICK")
	if file == "" {
		t.Skip("requires local build")
	}
	z, e := zip.OpenReader(file)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	if z.Comment != personalMarker || len(z.File) != 5 {
		t.Fatal("unexpected file layout")
	}
	raw, e := vault(&z.Reader)
	if e != nil {
		t.Fatal(e)
	}
	c, e := personalProfiles(raw)
	if e != nil || !c.valid() {
		t.Fatal("local profiles failed verification")
	}
	for _, a := range []asset{vc, sota, happ["arm64"], happ["x64"]} {
		f, e := z.Open(a.Name)
		if e != nil {
			t.Fatal(e)
		}
		_, e = writeVerified(t.TempDir(), a, f)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	t.Log("1 profile, Sota direct sign-in and 4 vendor hashes verified")
}
