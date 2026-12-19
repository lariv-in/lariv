package lib

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"maps"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	cachePrefixPhone = "otp:phone:"
	cachePrefixEmail = "otp:email:"
	otpExpiry        = 5 * time.Minute
	otpDigits        = 6
)

var errOTPSendFailed = errors.New("OTP send failed")

type cacheEntry struct {
	otp       string
	expiresAt time.Time
}

// MemoryCache holds pending OTP codes in process memory with lazy TTL eviction.
// It is safe for concurrent use.
type MemoryCache struct {
	mu    sync.Mutex
	store map[string]cacheEntry
	clock func() time.Time
}

func newMemoryCache() *MemoryCache {
	return &MemoryCache{store: map[string]cacheEntry{}, clock: time.Now}
}

func (c *MemoryCache) set(key, otp string, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.store[key] = cacheEntry{otp: otp, expiresAt: c.clock().Add(ttl)}
}

func (c *MemoryCache) get(key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.store[key]
	if !ok {
		return "", false
	}
	if c.clock().After(entry.expiresAt) {
		delete(c.store, key)
		return "", false
	}
	return entry.otp, true
}

func (c *MemoryCache) delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.store, key)
}

// generateOTP returns a uniformly random six-digit code.
func generateOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", otpDigits, n.Int64()), nil
}

// phoneCacheSuffix strips whitespace and leading plus signs, as MSG91 expects digits.
func phoneCacheSuffix(phone string) string {
	return strings.TrimLeft(strings.TrimSpace(phone), "+")
}

func cacheKeyPhone(phone string) string {
	return cachePrefixPhone + phoneCacheSuffix(phone)
}

// cacheKeyEmail lowercases the address and keeps only characters that are valid in an address.
func cacheKeyEmail(email string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(email)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '@' || r == '.' || r == '_' || r == '+' || r == '-':
			b.WriteRune(r)
		}
	}
	return cachePrefixEmail + b.String()
}

func storeOTPPhone(cache *MemoryCache, phone, otp string) {
	cache.set(cacheKeyPhone(phone), otp, otpExpiry)
}

func storeOTPEmail(cache *MemoryCache, email, otp string) {
	cache.set(cacheKeyEmail(email), otp, otpExpiry)
}

// verifyOTP checks a code for an email or phone identifier. A match is single-use.
func verifyOTP(cache *MemoryCache, identifier, otp string) bool {
	identifier = strings.TrimSpace(identifier)
	key := cacheKeyPhone(identifier)
	if strings.Contains(identifier, "@") {
		key = cacheKeyEmail(identifier)
	}
	stored, ok := cache.get(key)
	if !ok {
		log.Printf("otp: no code found for %s", identifier)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(stored), []byte(otp)) != 1 {
		log.Printf("otp: code mismatch for %s", identifier)
		return false
	}
	cache.delete(key)
	return true
}

// sendSMSOTP generates and stores a code, then sends it through MSG91. When the SMS
// template or auth key is not configured, the code is stored for verify only.
func sendSMSOTP(ctx context.Context, pool *pgxpool.Pool, cache *MemoryCache, phone string) error {
	prefs, err := loadPreferences(ctx, pool)
	if err != nil {
		return err
	}
	templateID := prefs.SMSOTPTemplateID
	if templateID == "" {
		templateID = prefs.OTPTemplateID
	}
	otp, err := generateOTP()
	if err != nil {
		return err
	}
	storeOTPPhone(cache, phone, otp)
	if templateID == "" {
		log.Printf("otp: SMS template not configured; code stored for verify only (phone %s)", phone)
		return nil
	}
	if prefs.MSG91AuthKey == "" {
		log.Printf("otp: MSG91 auth key not configured; code stored for verify only (phone %s)", phone)
		return nil
	}

	otpField := prefs.SMSOTPFieldName
	if otpField == "" {
		otpField = "otp"
	}
	recipient := map[string]any{
		"mobiles": phoneCacheSuffix(phone),
		otpField:  otp,
	}
	maps.Copy(recipient, extraFields(prefs))

	client := newMSG91Client(prefs.MSG91AuthKey)
	if _, err := client.sendSMSFlow(ctx, templateID, []map[string]any{recipient}, true); err != nil {
		log.Printf("otp: failed to send SMS OTP (phone %s): %v", phone, err)
		return errOTPSendFailed
	}
	return nil
}

// sendEmailOTP generates and stores a code, then emails it over SMTP. When the template
// or SMTP settings are missing, the code is stored for verify only.
func sendEmailOTP(ctx context.Context, pool *pgxpool.Pool, cache *MemoryCache, email string) error {
	prefs, err := loadPreferences(ctx, pool)
	if err != nil {
		return err
	}
	otp, err := generateOTP()
	if err != nil {
		return err
	}
	storeOTPEmail(cache, email, otp)
	if prefs.EmailOTPTemplateString == "" {
		log.Printf("otp: email template not configured; code stored for verify only (email %s)", email)
		return nil
	}
	if prefs.SMTPHost == "" || prefs.SMTPFrom == "" {
		log.Printf("otp: SMTP not configured; code stored for verify only (email %s)", email)
		return nil
	}

	body := strings.ReplaceAll(prefs.EmailOTPTemplateString, "$otp", otp)
	if err := sendOTPEmail(prefs, email, body); err != nil {
		log.Printf("otp: failed to send email OTP (email %s): %v", email, err)
		return errOTPSendFailed
	}
	return nil
}
