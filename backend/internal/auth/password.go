package auth

// Local email + password sign-in (AUTH_MODE=local) for pilots and teams without
// an identity provider. Passwords are stored as salted PBKDF2-HMAC-SHA256
// hashes; sessions reuse the signed cookie the OIDC flow issues.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	pbkdf2Iterations = 600_000 // OWASP 2023 guidance for PBKDF2-HMAC-SHA256
	saltBytes        = 16
	keyBytes         = 32
	MinPasswordLen   = 12

	maxFailures = 5
	lockFor     = 15 * time.Minute
)

// pbkdf2SHA256 implements RFC 8018 PBKDF2 with HMAC-SHA256 (the standard
// library only gained crypto/pbkdf2 after the Go version this module targets).
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hLen := prf.Size()
	blocks := (keyLen + hLen - 1) / hLen
	out := make([]byte, 0, blocks*hLen)
	buf := make([]byte, 4)
	u := make([]byte, hLen)
	t := make([]byte, hLen)
	for b := 1; b <= blocks; b++ {
		prf.Reset()
		prf.Write(salt)
		binary.BigEndian.PutUint32(buf, uint32(b))
		prf.Write(buf)
		u = prf.Sum(u[:0])
		copy(t, u)
		for i := 1; i < iter; i++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

// HashPassword returns "pbkdf2-sha256$<iter>$<salt>$<hash>".
func HashPassword(pw string) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk := pbkdf2SHA256([]byte(pw), salt, pbkdf2Iterations, keyBytes)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pbkdf2Iterations, enc.EncodeToString(salt), enc.EncodeToString(dk)), nil
}

// dummyHash is verified against when the account does not exist, so a wrong
// email takes as long as a wrong password and accounts cannot be enumerated.
var (
	dummyOnce sync.Once
	dummyHash string
)

// CheckPassword reports whether pw matches the stored hash. An empty hash
// (unknown user) still costs a full derivation.
func CheckPassword(hash, pw string) bool {
	if hash == "" {
		dummyOnce.Do(func() { dummyHash, _ = HashPassword("accreta-dummy-password") })
		hash = dummyHash
		_ = checkHash(hash, pw)
		return false
	}
	return checkHash(hash, pw)
}

func checkHash(hash, pw string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err1 := enc.DecodeString(parts[2])
	want, err2 := enc.DecodeString(parts[3])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(pw), salt, iter, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// ValidatePassword enforces the minimum password policy.
func ValidatePassword(pw string) error {
	if len([]rune(pw)) < MinPasswordLen {
		return fmt.Errorf("password must be at least %d characters", MinPasswordLen)
	}
	var letter, other bool
	for _, r := range pw {
		if unicode.IsLetter(r) {
			letter = true
		} else {
			other = true
		}
	}
	if !letter || !other {
		return errors.New("password must mix letters with digits or symbols")
	}
	return nil
}

// GeneratePassword returns a random password that satisfies ValidatePassword.
func GeneratePassword() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b) + "-7"
}

// Limiter locks an account after repeated failed sign-ins.
type Limiter struct {
	mu   sync.Mutex
	fail map[string]*attempts
	now  func() time.Time
}

type attempts struct {
	n     int
	until time.Time
}

func NewLimiter() *Limiter { return &Limiter{fail: map[string]*attempts{}, now: time.Now} }

// Locked reports whether the key is locked and for how long.
func (l *Limiter) Locked(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.fail[key]
	if a == nil || a.until.IsZero() {
		return false, 0
	}
	if d := a.until.Sub(l.now()); d > 0 {
		return true, d
	}
	delete(l.fail, key)
	return false, 0
}

// Fail records a failed attempt and reports whether the account is now locked.
func (l *Limiter) Fail(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.fail[key]
	if a == nil {
		a = &attempts{}
		l.fail[key] = a
	}
	a.n++
	if a.n >= maxFailures {
		a.until = l.now().Add(lockFor)
		return true
	}
	return false
}

func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	delete(l.fail, key)
	l.mu.Unlock()
}
