package domain

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

var ErrPassword = errors.New("password must contain 15–128 characters and must not be common or compromised")

type Blocklist map[[32]byte]struct{}

// Lowercase entries of 15–128 characters from @zxcvbn-ts/language-common 4.2.0.
//
//go:embed compromised.sha256
var compromised string

// ReadBlocklist augments the bundled list with one SHA-256 digest per line.
func ReadBlocklist(r io.Reader) (Blocklist, error) {
	list := make(Blocklist)
	s := bufio.NewScanner(io.MultiReader(strings.NewReader(compromised), r))
	for s.Scan() {
		b, err := hex.DecodeString(strings.TrimSpace(s.Text()))
		if err != nil || len(b) != sha256.Size {
			return nil, errors.New("invalid password blocklist digest")
		}
		list[[32]byte(b)] = struct{}{}
	}
	return list, s.Err()
}

func (list Blocklist) Validate(password string) error {
	if n := utf8.RuneCountInString(password); n < 15 || n > 128 {
		return ErrPassword
	}
	p := strings.ToLower(strings.TrimSpace(password))
	for _, candidate := range []string{password, p} {
		if _, found := list[sha256.Sum256([]byte(candidate))]; found {
			return ErrPassword
		}
	}
	switch p {
	case "", "correct horse battery staple", "correcthorsebatterystaple",
		"this is a password", "thisismypassword", "iloveyou123456789",
		"qwertyuiopasdfghjkl", "qwertyuiopasdfghjklzxcvbnm",
		"1q2w3e4r5t6y7u8i9o0p", "пароль123456789", "мой пароль 123456":
		return ErrPassword
	}
	for _, word := range []string{"password", "qwerty", "пароль", "1234567890", "123456789", "12345678", "123456", "abc123", "abcd", "asdf", "йцукен"} {
		tail, starts := strings.CutPrefix(p, word)
		if !starts {
			continue
		}
		if strings.HasPrefix(strings.Repeat(word, len(p)/len(word)+1), p) || strings.TrimRight(tail, "0123456789!@#$%") == "" {
			return ErrPassword
		}
	}
	return nil
}

func HashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	return encodePassword(password, salt)
}

func encodePassword(password string, salt []byte) string {
	const memory, iterations, threads = 64 * 1024, 3, 1
	key := argon2.IDKey([]byte(password), salt, iterations, memory, threads, 32)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, iterations, threads, enc.EncodeToString(salt), enc.EncodeToString(key))
}

func MatchesPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	var salt []byte
	if len(parts) == 6 {
		salt, _ = base64.RawStdEncoding.DecodeString(parts[4])
	}
	// Use the same Argon2 cost for unknown accounts and malformed records.
	valid := len(salt) == 16
	if !valid {
		salt = make([]byte, 16)
	}
	candidate := encodePassword(password, salt)
	return valid && subtle.ConstantTimeCompare([]byte(candidate), []byte(encoded)) == 1
}
