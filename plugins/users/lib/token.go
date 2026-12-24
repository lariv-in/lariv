package lib

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

const (
	tokenTTL    = 24 * time.Hour
	tokenLeeway = 24 * time.Hour
	jwtIssuer   = "lariv"
)

// Config is the [users] TOML table. Empty SigningKey or JwtIssuer values are
// replaced with random 64-byte ephemeral keys for the lifetime of the process;
// non-empty values that fail base64 decoding or are not exactly 64 bytes cause
// token signing and verification to return an error on first use.
type Config struct {
	SigningKey      string `toml:"signingKey"`      // Base64-encoded 64-byte HS512 signing key.
	JwtIssuer       string `toml:"jwtIssuer"`       // Base64-encoded 64-byte secret folded into the JWT aud claim.
	DefaultTimezone string `toml:"defaultTimezone"` // Optional default IANA timezone (fallback: "Asia/Kolkata").
}

type keyBox struct {
	mu      sync.Mutex
	ready   bool
	signing []byte
	issuer  []byte
}

func installKeys(app *core.App) {
	app.SetItem(&Config{}, "config", "users")
	app.SetItem(&keyBox{}, "users", "auth_keys")
}

func signingMaterial(app *core.App) (signing []byte, issuer []byte, err error) {
	box, ok := app.GetItem[*keyBox]("users", "auth_keys")
	if !ok || box == nil {
		return nil, nil, errors.New("users auth keys are not initialized")
	}
	box.mu.Lock()
	defer box.mu.Unlock()
	if box.ready {
		return box.signing, box.issuer, nil
	}
	cfg, ok := app.GetItem[*Config]("config", "users")
	if !ok || cfg == nil {
		return nil, nil, errors.New("users config not found")
	}
	box.signing, err = decodeKey(cfg.SigningKey)
	if err != nil {
		return nil, nil, fmt.Errorf("signingKey: %w", err)
	}
	box.issuer, err = decodeKey(cfg.JwtIssuer)
	if err != nil {
		return nil, nil, fmt.Errorf("jwtIssuer: %w", err)
	}
	box.ready = true
	return box.signing, box.issuer, nil
}

func decodeKey(raw string) ([]byte, error) {
	if raw == "" {
		buf := make([]byte, 64)
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}
		return buf, nil
	}
	buf, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, err
	}
	if len(buf) != 64 {
		return nil, fmt.Errorf("key must be 64 bytes, got %d", len(buf))
	}
	return buf, nil
}

func audience(issuer []byte) string {
	return "lariv-" + base64.StdEncoding.EncodeToString(issuer)
}

// tokenSubject binds the JWT to the user's current password salt so changing
// a password immediately invalidates all previously issued session cookies.
func tokenSubject(user *User) string {
	return strconv.FormatInt(user.ID, 10) + "-" + base64.StdEncoding.EncodeToString(user.PasswordSalt)
}

func subjectsMatch(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func signToken(app *core.App, user *User, now time.Time) (string, time.Time, error) {
	signing, issuer, err := signingMaterial(app)
	if err != nil {
		return "", time.Time{}, err
	}
	expires := now.Add(tokenTTL)
	claims := jwt.RegisteredClaims{
		Issuer:    jwtIssuer,
		Subject:   tokenSubject(user),
		Audience:  jwt.ClaimStrings{audience(issuer)},
		ExpiresAt: jwt.NewNumericDate(expires),
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ID:        uuid.NewString(),
	}
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString(signing)
	if err != nil {
		return "", time.Time{}, err
	}
	return raw, expires, nil
}

// parseToken verifies the HS512 signature, fixed issuer, derived audience,
// expiration (with tokenLeeway), and requires an explicit nbf claim.
func parseToken(app *core.App, raw string) (int64, string, error) {
	signing, issuer, err := signingMaterial(app)
	if err != nil {
		return 0, "", err
	}
	claims := &jwt.RegisteredClaims{}
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS512.Alg()}),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithAudience(audience(issuer)),
		jwt.WithLeeway(tokenLeeway),
		jwt.WithExpirationRequired(),
	)
	if _, err := parser.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		return signing, nil
	}); err != nil {
		return 0, "", err
	}
	if claims.NotBefore == nil {
		return 0, "", errors.New("token is missing nbf")
	}
	id, err := subjectID(claims.Subject)
	if err != nil {
		return 0, "", err
	}
	return id, claims.Subject, nil
}

func subjectID(subject string) (int64, error) {
	idPart, saltPart, ok := strings.Cut(subject, "-")
	if !ok || saltPart == "" {
		return 0, errors.New("token subject is invalid")
	}
	id, err := strconv.ParseInt(idPart, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("token subject is invalid")
	}
	return id, nil
}
