package social

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/nacl/box"
)

// Розміри, узгоджені з worker/friends.js.
const (
	PublicKeyBytes = 32
	SecretKeyBytes = 32
	SharedKeyBytes = 32
	NonceBytes     = 24

	BoxOverhead = box.Overhead

	MaxPlaintextBytes = 1200

	maxCiphertextB64Len = 2000
	publicKeyB64MinLen  = 40
	publicKeyB64MaxLen  = 48
)

// Криптографічні ключі.
type (
	PublicKey [PublicKeyBytes]byte
	SecretKey [SecretKeyBytes]byte
	SharedKey [SharedKeyBytes]byte
	Nonce     [NonceBytes]byte
)

// Помилки крипто-шару.
var (
	ErrCryptoInvalidKey  = errors.New("social:crypto_bad_key")
	ErrCryptoDecryptFail = errors.New("social:crypto_decrypt_failed")
	ErrCryptoTooLarge    = errors.New("social:crypto_too_large")
)

// GenerateIdentity створює нову пару ключів.
func GenerateIdentity() (PublicKey, SecretKey, error) {
	pub, priv, err := box.GenerateKey(rand.Reader)
	if err != nil {
		return PublicKey{}, SecretKey{}, fmt.Errorf("social:crypto_rand")
	}
	return PublicKey(*pub), SecretKey(*priv), nil
}

// Precompute обчислює спільний секрет ECDH(власний приватний, публічний друга).
func Precompute(peer PublicKey, own SecretKey) SharedKey {
	var shared [SharedKeyBytes]byte
	var p, o [32]byte = peer, own
	box.Precompute(&shared, &p, &o)
	return SharedKey(shared)
}

// Encrypt шифрує plaintext спільним секретом і повертає (ciphertextB64, nonceB64).
func Encrypt(shared SharedKey, plaintext []byte) (ciphertextB64, nonceB64 string, err error) {
	if len(plaintext) == 0 {
		return "", "", ErrBadInput
	}
	if len(plaintext) > MaxPlaintextBytes {
		return "", "", ErrCryptoTooLarge
	}
	var nonce [NonceBytes]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", "", fmt.Errorf("social:crypto_rand")
	}
	sk := [SharedKeyBytes]byte(shared)
	sealed := box.SealAfterPrecomputation(nil, plaintext, &nonce, &sk)
	return base64.StdEncoding.EncodeToString(sealed), base64.StdEncoding.EncodeToString(nonce[:]), nil
}

// Decrypt розшифровує повідомлення.
func Decrypt(shared SharedKey, ciphertextB64, nonceB64 string) ([]byte, error) {
	if ciphertextB64 == "" || nonceB64 == "" || len(ciphertextB64) > maxCiphertextB64Len {
		return nil, ErrCryptoDecryptFail
	}
	ct, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil || len(ct) <= BoxOverhead {
		return nil, ErrCryptoDecryptFail
	}
	nb, err := base64.StdEncoding.DecodeString(nonceB64)
	if err != nil || len(nb) != NonceBytes {
		return nil, ErrCryptoDecryptFail
	}
	var nonce [NonceBytes]byte
	copy(nonce[:], nb)
	sk := [SharedKeyBytes]byte(shared)
	out, ok := box.OpenAfterPrecomputation(nil, ct, &nonce, &sk)
	if !ok {
		return nil, ErrCryptoDecryptFail
	}
	return out, nil
}

// EncodePublicKey повертає стандартний base64 (44 символи) — рівно те, що приймає POST /friends/key.
func EncodePublicKey(pk PublicKey) string {
	return base64.StdEncoding.EncodeToString(pk[:])
}

// DecodePublicKey перевіряє довжину до декодування.
func DecodePublicKey(s string) (PublicKey, error) {
	var pk PublicKey
	if len(s) < publicKeyB64MinLen || len(s) > publicKeyB64MaxLen {
		return pk, ErrCryptoInvalidKey
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(raw) != PublicKeyBytes {
		return pk, ErrCryptoInvalidKey
	}
	copy(pk[:], raw)
	return pk, nil
}

// publicFromSecret виводить публічний ключ із приватного (Curve25519, basepoint-multiplication).
func publicFromSecret(sec SecretKey) (PublicKey, bool) {
	s := sec
	out, err := curve25519.X25519(s[:], curve25519.Basepoint)
	if err != nil || len(out) != PublicKeyBytes {
		return PublicKey{}, false
	}
	var pk PublicKey
	copy(pk[:], out)
	return pk, true
}
