package gosta

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"strings"
)

const pbkdf2Iterations = 100000
const pbkdf2Prefix = "pbkdf2-sha256"

// SHA256Hex returns hex SHA-256.
func SHA256Hex(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }

// HMACSHA256Hex returns hex HMAC-SHA256.
func HMACSHA256Hex(key, data []byte) string {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return hex.EncodeToString(m.Sum(nil))
}

// RandomToken returns a random URL-safe token.
func RandomToken(n int) string {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	out := make([]byte, n)
	for i := range out {
		out[i] = chars[int(b[i])%len(chars)]
	}
	return string(out)
}

// RandomNumeric returns n digits.
func RandomNumeric(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	var sb strings.Builder
	for _, c := range b {
		sb.WriteByte(byte('0' + int(c)%10))
	}
	return sb.String()
}

// RandomBytes returns n random bytes.
func RandomBytes(n int) []byte { b := make([]byte, n); _, _ = rand.Read(b); return b }

// GenerateAppKey returns `base64:...` 32 bytes.
func GenerateAppKey() string { return "base64:" + base64.StdEncoding.EncodeToString(RandomBytes(32)) }

// HashPassword hashes a password (PBKDF2-HMAC-SHA256).
func HashPassword(password string) string {
	salt := RandomBytes(16)
	hash := pbkdf2HMACSHA256([]byte(password), salt, pbkdf2Iterations, 32)
	return pbkdf2Prefix + "$" + strconv.Itoa(pbkdf2Iterations) + "$" + base64.StdEncoding.EncodeToString(salt) + "$" + base64.StdEncoding.EncodeToString(hash)
}

// VerifyPassword verifies a password against a hash.
func VerifyPassword(password, hashed string) bool {
	parts := strings.Split(hashed, "$")
	if len(parts) != 4 || parts[0] != pbkdf2Prefix {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	expected, err := base64.StdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	got := pbkdf2HMACSHA256([]byte(password), salt, iter, len(expected))
	return subtle.ConstantTimeCompare(got, expected) == 1
}

func pbkdf2HMACSHA256(password, salt []byte, iterations, keylen int) []byte {
	prf := func(key, data []byte) []byte { m := hmac.New(sha256.New, key); m.Write(data); return m.Sum(nil) }
	numBlocks := (keylen + sha256.Size - 1) / sha256.Size
	var out []byte
	for block := 1; block <= numBlocks; block++ {
		// U1
		var blockSalt []byte
		blockSalt = append(blockSalt, salt...)
		blockSalt = append(blockSalt, byte(block>>24), byte(block>>16), byte(block>>8), byte(block))
		u := prf(password, blockSalt)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iterations; i++ {
			u = prf(password, u)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keylen]
}
