// Package crypto locks, opens and hashes values with keys from the standard library.
// Business code never calls it with a readable NIK directly; identity does.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Master locks the keys in encryption_key. It comes from a file and is never stored in the database.
type Master struct {
	ID  string
	key []byte
}

func LoadMaster(path string) (*Master, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("master key file: %w", err)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != 32 {
		return nil, errors.New("master key file must hold 64 hexadecimal characters")
	}
	sum := sha256.Sum256(key)
	return &Master{ID: hex.EncodeToString(sum[:4]), key: key}, nil
}

// NewMasterHex makes a new master key for a fresh installation.
func NewMasterHex() string { return hex.EncodeToString(Random(32)) }

func (m *Master) Lock(raw []byte, aad string) ([]byte, error)      { return seal(m.key, raw, aad) }
func (m *Master) Unlock(locked []byte, aad string) ([]byte, error) { return open(m.key, locked, aad) }

// Derive gives a key for one purpose, such as signing sign-in tokens.
func (m *Master) Derive(purpose string) []byte {
	k, err := hkdf.Key(sha256.New, m.key, nil, purpose, 32)
	if err != nil {
		panic(err)
	}
	return k
}

// Seal encrypts with AES-256-GCM; aad ties the value to its place, so a copied value fails to open.
func Seal(key, plain []byte, aad string) ([]byte, error)  { return seal(key, plain, aad) }
func Open(key, sealed []byte, aad string) ([]byte, error) { return open(key, sealed, aad) }

func seal(key, plain []byte, aad string) ([]byte, error) {
	g, err := gcm(key)
	if err != nil {
		return nil, err
	}
	nonce := Random(g.NonceSize())
	return g.Seal(nonce, nonce, plain, []byte(aad)), nil
}

func open(key, sealed []byte, aad string) ([]byte, error) {
	g, err := gcm(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < g.NonceSize() {
		return nil, errors.New("sealed value too short")
	}
	return g.Open(nil, sealed[:g.NonceSize()], sealed[g.NonceSize():], []byte(aad))
}

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func HMAC(key []byte, value string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(value))
	return m.Sum(nil)
}

func SHA256(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}

func Random(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

func RandomToken() string { return base64.RawURLEncoding.EncodeToString(Random(32)) }

// Passwords and one-time codes: argon2id in a PHC string, so parameters can be raised later.
const (
	argonTime    = 2
	argonMemory  = 64 * 1024
	argonThreads = 2
)

func HashPassword(password string) string {
	salt := Random(16)
	sum := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, 32)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(sum))
}

func VerifyPassword(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var mem, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &t, &p); err != nil {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, t, mem, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// DummyVerify spends the same time as a real check, so a missing account can't be told apart.
func DummyVerify() { VerifyPassword(dummyHash, "x") }

var dummyHash = HashPassword("not-a-real-password")
