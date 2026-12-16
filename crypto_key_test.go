package main

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestPBKDF2SHA256RFC6070(t *testing.T) {
	// Standard PBKDF2-HMAC-SHA256 test vectors
	tests := []struct {
		password string
		salt     string
		iter     int
		keyLen   int
		wantHex  string
	}{
		{
			password: "password",
			salt:     "salt",
			iter:     1,
			keyLen:   32,
			wantHex:  "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b",
		},
		{
			password: "password",
			salt:     "salt",
			iter:     2,
			keyLen:   32,
			wantHex:  "ae4d0c95af6b46d32d0adff928f06dd02a303f8ef3c251dfd6e2d85a95474c43",
		},
	}

	for _, tt := range tests {
		got := pbkdf2SHA256([]byte(tt.password), []byte(tt.salt), tt.iter, tt.keyLen)
		gotHex := hex.EncodeToString(got)
		if gotHex != tt.wantHex {
			t.Errorf("pbkdf2SHA256(iter=%d) = %s, want %s", tt.iter, gotHex, tt.wantHex)
		}
	}
}

func TestEncryptDecryptAPIKeyRoundTrip(t *testing.T) {
	keys := []string{
		"sk-proj-1234567890abcdef",
		"ключ-с-юникодом-!@#$%^&*()",
		"",
	}
	master := "correct horse battery staple"

	for _, key := range keys {
		enc1, err := encryptAPIKey(key, master)
		if err != nil {
			t.Fatalf("encryptAPIKey(%q) unexpected error: %v", key, err)
		}
		if !isEncryptedKey(enc1) {
			t.Errorf("isEncryptedKey(%q) = false, want true", enc1)
		}

		enc2, err := encryptAPIKey(key, master)
		if err != nil {
			t.Fatalf("encryptAPIKey second call unexpected error: %v", err)
		}
		if enc1 == enc2 {
			t.Errorf("repeated encryptAPIKey calls produced identical ciphertext, expected random salt and nonce")
		}

		dec, err := decryptAPIKey(enc1, master)
		if err != nil {
			t.Fatalf("decryptAPIKey(%q) unexpected error: %v", key, err)
		}
		if dec != key {
			t.Errorf("decryptAPIKey = %q, want %q", dec, key)
		}
	}
}

func TestDecryptAPIKeyErrors(t *testing.T) {
	if _, err := encryptAPIKey("sk-test", ""); err == nil {
		t.Errorf("expected error when encrypting with empty master password")
	}

	enc, err := encryptAPIKey("sk-secret-value", "my-master-pass")
	if err != nil {
		t.Fatalf("encryptAPIKey error: %v", err)
	}

	// Wrong password
	if _, err := decryptAPIKey(enc, "wrong-pass"); !errors.Is(err, errInvalidMasterPassword) {
		t.Errorf("wrong password error = %v, want errInvalidMasterPassword", err)
	}

	// Tampered ciphertext
	parts := strings.Split(strings.TrimPrefix(enc, encryptedKeyPrefix), ":")
	if len(parts) != 3 {
		t.Fatalf("unexpected encrypted format: %s", enc)
	}
	tamperedChar := "A"
	if strings.HasPrefix(parts[2], "A") {
		tamperedChar = "B"
	}
	tampered := encryptedKeyPrefix + parts[0] + ":" + parts[1] + ":" + tamperedChar + parts[2][1:]
	if _, err := decryptAPIKey(tampered, "my-master-pass"); err == nil {
		t.Errorf("expected error for tampered ciphertext")
	}

	// Malformed formats
	malformed := []string{
		"",
		"sk-plaintext",
		"enc:v1:onlytwo:parts",
		"enc:v1:invalid!base64:nonce:ct",
		"enc:v1:c2hvcnQ=:bm9uY2U=:Y3Q=", // salt shorter than 16 bytes
	}
	for _, m := range malformed {
		if _, err := decryptAPIKey(m, "my-master-pass"); err == nil {
			t.Errorf("expected error for malformed input %q", m)
		}
	}
}

func TestMaskAPIKey(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", "(не задан)"},
		{"   ", "(не задан)"},
		{"short", "****"},
		{"12345678", "****"},
		{"sk-1234567890abcd", "sk-...abcd"},
	}

	for _, tt := range tests {
		got := maskAPIKey(tt.in)
		if got != tt.want {
			t.Errorf("maskAPIKey(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
