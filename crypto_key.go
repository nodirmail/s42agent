package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	encryptedKeyPrefix = "enc:v1:"
	pbkdf2Iterations   = 200000
	pbkdf2SaltLen      = 16
	aes256KeyLen       = 32
)

var errInvalidMasterPassword = errors.New("неверный мастер-пароль или поврежденный зашифрованный ключ")

// isEncryptedKey reports whether val uses the encrypted key format ("enc:v1:...").
func isEncryptedKey(val string) bool {
	return strings.HasPrefix(strings.TrimSpace(val), encryptedKeyPrefix)
}

// pbkdf2SHA256 derives a key of keyLen bytes using PBKDF2-HMAC-SHA256 (RFC 2898).
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hashLen := prf.Size()
	numBlocks := (keyLen + hashLen - 1) / hashLen
	dk := make([]byte, 0, numBlocks*hashLen)
	U := make([]byte, hashLen)
	T := make([]byte, hashLen)
	var blockNum [4]byte

	for block := 1; block <= numBlocks; block++ {
		prf.Reset()
		prf.Write(salt)
		binary.BigEndian.PutUint32(blockNum[:], uint32(block))
		prf.Write(blockNum[:])
		dkBlock := prf.Sum(U[:0])
		copy(T, dkBlock)

		for n := 2; n <= iter; n++ {
			prf.Reset()
			prf.Write(U)
			prf.Sum(U[:0])
			for k := 0; k < hashLen; k++ {
				T[k] ^= U[k]
			}
		}
		dk = append(dk, T...)
	}
	return dk[:keyLen]
}

// encryptAPIKey encrypts plaintext with AES-256-GCM using a key derived from masterPassword.
func encryptAPIKey(plaintext, masterPassword string) (string, error) {
	if masterPassword == "" {
		return "", fmt.Errorf("мастер-пароль не может быть пустым")
	}

	salt := make([]byte, pbkdf2SaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", fmt.Errorf("ошибка генерации соли: %w", err)
	}

	derivedKey := pbkdf2SHA256([]byte(masterPassword), salt, pbkdf2Iterations, aes256KeyLen)
	block, err := aes.NewCipher(derivedKey)
	if err != nil {
		return "", fmt.Errorf("ошибка инициализации AES: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("ошибка инициализации GCM: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("ошибка генерации nonce: %w", err)
	}

	ciphertext := gcm.Seal(nil, nonce, []byte(plaintext), []byte("enc:v1"))
	return encryptedKeyPrefix +
		base64.StdEncoding.EncodeToString(salt) + ":" +
		base64.StdEncoding.EncodeToString(nonce) + ":" +
		base64.StdEncoding.EncodeToString(ciphertext), nil
}

// decryptAPIKey decrypts an "enc:v1:<salt>:<nonce>:<ciphertext>" string using masterPassword.
func decryptAPIKey(encoded, masterPassword string) (string, error) {
	trimmed := strings.TrimSpace(encoded)
	if !isEncryptedKey(trimmed) {
		return "", fmt.Errorf("некорректный префикс зашифрованного ключа")
	}

	payload := strings.TrimPrefix(trimmed, encryptedKeyPrefix)
	parts := strings.Split(payload, ":")
	if len(parts) != 3 {
		return "", fmt.Errorf("некорректный формат зашифрованного ключа")
	}

	salt, err := base64.StdEncoding.DecodeString(parts[0])
	if err != nil || len(salt) != pbkdf2SaltLen {
		return "", fmt.Errorf("некорректная соль в зашифрованном ключе")
	}

	nonce, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return "", fmt.Errorf("некорректный nonce в зашифрованном ключе")
	}

	ciphertext, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return "", fmt.Errorf("некорректный шифротекст в зашифрованном ключе")
	}

	derivedKey := pbkdf2SHA256([]byte(masterPassword), salt, pbkdf2Iterations, aes256KeyLen)
	block, err := aes.NewCipher(derivedKey)
	if err != nil {
		return "", fmt.Errorf("ошибка инициализации AES: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("ошибка инициализации GCM: %w", err)
	}

	if len(nonce) != gcm.NonceSize() {
		return "", fmt.Errorf("некорректная длина nonce")
	}

	plain, err := gcm.Open(nil, nonce, ciphertext, []byte("enc:v1"))
	if err != nil {
		return "", errInvalidMasterPassword
	}
	return string(plain), nil
}

// maskAPIKey returns a safe display representation of an API key.
func maskAPIKey(key string) string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return "(не задан)"
	}
	if len(trimmed) <= 8 {
		return "****"
	}
	return trimmed[:3] + "..." + trimmed[len(trimmed)-4:]
}
