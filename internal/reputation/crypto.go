package reputation

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	hkdfSalt       = "socl-x-reputation-v1"
	hkdfEncInfo    = "reputation-aes-256-gcm"
	hkdfHMACInfo   = "reputation-hmac-blind-index"
	cipherPrefix   = "r1:"
	backupMagic    = "SOCLREP1\n"
)

// Cipher performs domain-separated AES-256-GCM encryption and HMAC-SHA256 blind indexing
// for the reputation vault. Keys are derived from REPUTATION_MASTER_KEY (or fallback secret)
// via HKDF-SHA256 and never reuse the JWXT credential vault key.
type Cipher struct {
	encKey  []byte
	hmacKey []byte
}

func NewCipher(masterKey string) (*Cipher, error) {
	if masterKey == "" {
		return nil, errors.New("reputation master key cannot be empty")
	}
	encKey, err := hkdf.Key(sha256.New, []byte(masterKey), []byte(hkdfSalt), hkdfEncInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("derive reputation enc key: %w", err)
	}
	hmacKey, err := hkdf.Key(sha256.New, []byte(masterKey), []byte(hkdfSalt), hkdfHMACInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("derive reputation hmac key: %w", err)
	}
	return &Cipher{encKey: encKey, hmacKey: hmacKey}, nil
}

func (c *Cipher) encryptBytes(raw []byte, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(c.encKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, raw, aad), nil
}

func (c *Cipher) decryptBytes(sealed []byte, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(c.encKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, errors.New("ciphertext too short")
	}
	nonce, ct := sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ct, aad)
}

func (c *Cipher) EncryptJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sealed, err := c.encryptBytes(raw, []byte(cipherPrefix))
	if err != nil {
		return "", err
	}
	return cipherPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func (c *Cipher) DecryptJSON(ciphertext string, dst any) error {
	if !strings.HasPrefix(ciphertext, cipherPrefix) {
		return errors.New("unsupported reputation ciphertext format")
	}
	sealed, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, cipherPrefix))
	if err != nil {
		return err
	}
	raw, err := c.decryptBytes(sealed, []byte(cipherPrefix))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

// BlindIndex computes an irreversible domain-separated HMAC-SHA256 hex digest.
func (c *Cipher) BlindIndex(domain, value string) string {
	mac := hmac.New(sha256.New, c.hmacKey)
	_, _ = mac.Write([]byte(domain))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *Cipher) SealBackup(bundle BackupBundle) ([]byte, error) {
	raw, err := json.Marshal(bundle)
	if err != nil {
		return nil, err
	}
	sealed, err := c.encryptBytes(raw, []byte(backupMagic))
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(backupMagic)+len(sealed))
	out = append(out, backupMagic...)
	out = append(out, sealed...)
	return out, nil
}

func (c *Cipher) OpenBackup(raw []byte) (*BackupBundle, error) {
	magic := []byte(backupMagic)
	if !bytes.HasPrefix(raw, magic) {
		return nil, errors.New("invalid backup header")
	}
	pt, err := c.decryptBytes(raw[len(magic):], magic)
	if err != nil {
		return nil, fmt.Errorf("decrypt backup: %w", err)
	}
	var bundle BackupBundle
	if err := json.Unmarshal(pt, &bundle); err != nil {
		return nil, fmt.Errorf("decode backup: %w", err)
	}
	return &bundle, nil
}
