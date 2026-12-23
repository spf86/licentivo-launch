package security

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

var (
	ErrBusy   = errors.New("password hashing capacity exhausted")
	hashSlots = make(chan struct{}, max(2, runtime.GOMAXPROCS(0)))
)

type argonParams struct {
	memory  uint32
	time    uint32
	threads uint8
}

var currentArgon = argonParams{memory: 64 * 1024, time: 3, threads: 4}

func acquireHashSlot(ctx context.Context) (func(), error) {
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case hashSlots <- struct{}{}:
		return func() { <-hashSlots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrBusy
	}
}

func HashPasswordContext(ctx context.Context, password string) (string, error) {
	if len(password) < 12 || len(password) > 128 {
		return "", errors.New("password must contain 12–128 bytes")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	release, err := acquireHashSlot(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	p := currentArgon
	key := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, 32)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", p.memory, p.time, p.threads, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func HashPassword(password string) (string, error) {
	return HashPasswordContext(context.Background(), password)
}

func VerifyPasswordContext(ctx context.Context, encoded, password string) (ok bool, needsRehash bool, err error) {
	if len(password) > 128 || len(encoded) > 512 {
		return false, false, nil
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false, false, nil
	}
	var p argonParams
	var extra string
	if n, scanErr := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d%s", &p.memory, &p.time, &p.threads, &extra); (n != 3 && scanErr == nil) || p.memory < 19456 || p.memory > 256*1024 || p.time < 1 || p.time > 10 || p.threads < 1 || p.threads > 16 {
		return false, false, nil
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) != 16 {
		return false, false, nil
	}
	key, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(key) != 32 {
		return false, false, nil
	}
	release, err := acquireHashSlot(ctx)
	if err != nil {
		return false, false, err
	}
	defer release()
	actual := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, 32)
	if subtle.ConstantTimeCompare(actual, key) != 1 {
		return false, false, nil
	}
	return true, p != currentArgon, nil
}

func VerifyPassword(encoded, password string) bool {
	ok, _, _ := VerifyPasswordContext(context.Background(), encoded, password)
	return ok
}

func ID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

func Token() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func Digest(value string) []byte { h := sha256.Sum256([]byte(value)); return h[:] }
