package main

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
)

const personalMarker = "Windows-VPN-Setup/2"

var errPersonal = errors.New("повреждены данные персонального установщика")

// An unattended portable package necessarily gives its holder access to both
// profiles. The self-contained envelope detects corruption, not possession.
func personalProfiles(raw []byte) (credentials, error) {
	var c credentials
	if len(raw) < 64 || len(raw) > 65536 || string(raw[:4]) != "VPN2" {
		return c, errPersonal
	}
	block, err := aes.NewCipher(raw[4:36])
	if err != nil {
		return c, errPersonal
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return c, errPersonal
	}
	plain, err := g.Open(nil, raw[36:48], raw[48:], raw[:4])
	if err != nil {
		return c, errPersonal
	}
	defer clear(plain)
	if json.Unmarshal(plain, &c) != nil || !c.valid() || len(c.Happ) != 1 || !c.Happ[0].Verified || c.Happ[0].Warsaw {
		return credentials{}, errPersonal
	}
	return c, nil
}
