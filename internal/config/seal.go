package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const sealPrefix = "enc:v1:"

func configKey() ([]byte, error) {
	value := strings.TrimSpace(os.Getenv("ZEPP_CONFIG_KEY"))
	if file := strings.TrimSpace(os.Getenv("ZEPP_CONFIG_KEY_FILE")); value == "" && file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read config key: %w", err)
		}
		value = strings.TrimSpace(string(b))
	}
	if value == "" {
		return nil, nil
	}
	sum := sha256.Sum256([]byte(value))
	return sum[:], nil
}

func sealProfile(p *Profile, key []byte) error {
	sealed, err := sealSecret(p.AppToken, key)
	if err != nil {
		return err
	}
	p.AppToken = sealed
	return nil
}

func openProfile(p *Profile, key []byte) error {
	open, err := openSecret(p.AppToken, key)
	if err != nil {
		return err
	}
	p.AppToken = open
	return nil
}

func sealSecret(value string, key []byte) (string, error) {
	if value == "" || strings.HasPrefix(value, sealPrefix) {
		return value, nil
	}
	if len(key) == 0 {
		return value, nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(value), nil)
	return sealPrefix + base64.RawStdEncoding.EncodeToString(out), nil
}

func openSecret(value string, key []byte) (string, error) {
	if !strings.HasPrefix(value, sealPrefix) {
		return value, nil
	}
	if len(key) == 0 {
		return "", errors.New("encrypted config requires ZEPP_CONFIG_KEY or ZEPP_CONFIG_KEY_FILE")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(value, sealPrefix))
	if err != nil {
		return "", errors.New("invalid encrypted secret")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("invalid encrypted secret")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", errors.New("cannot decrypt secret with this key")
	}
	return string(plain), nil
}
