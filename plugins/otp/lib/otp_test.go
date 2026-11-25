package lib

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

var sixDigits = regexp.MustCompile(`^[0-9]{6}$`)

func TestGenerateOTPIsSixDigits(t *testing.T) {
	for i := 0; i < 200; i++ {
		otp, err := generateOTP()
		if err != nil {
			t.Fatal(err)
		}
		if !sixDigits.MatchString(otp) {
			t.Fatalf("OTP %q is not six digits", otp)
		}
	}
}

func TestMemoryCacheExpiresAndDeletes(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	cache := newMemoryCache()
	cache.clock = func() time.Time { return now }

	cache.set("k", "123456", otpExpiry)
	if got, ok := cache.get("k"); !ok || got != "123456" {
		t.Fatalf("get before expiry = %q, %v", got, ok)
	}
	now = now.Add(otpExpiry + time.Second)
	if _, ok := cache.get("k"); ok {
		t.Fatal("expired code was returned")
	}

	cache.set("j", "654321", otpExpiry)
	cache.delete("j")
	if _, ok := cache.get("j"); ok {
		t.Fatal("deleted code was returned")
	}
}

func TestVerifyOTPIsSingleUse(t *testing.T) {
	cache := newMemoryCache()
	storeOTPPhone(cache, "+919876543210", "123456")

	if verifyOTP(cache, "+919876543210", "000000") {
		t.Fatal("wrong code was accepted")
	}
	if !verifyOTP(cache, "+919876543210", "123456") {
		t.Fatal("correct code was rejected")
	}
	if verifyOTP(cache, "+919876543210", "123456") {
		t.Fatal("code was accepted twice")
	}
}

func TestPhoneKeyIgnoresLeadingPlus(t *testing.T) {
	cache := newMemoryCache()
	storeOTPPhone(cache, "+919876543210", "424242")
	if !verifyOTP(cache, "919876543210", "424242") {
		t.Fatal("phone with and without leading plus should share a key")
	}
}

func TestEmailKeyIsNormalized(t *testing.T) {
	if got := cacheKeyEmail("  User@Example.COM "); got != "otp:email:user@example.com" {
		t.Fatalf("cacheKeyEmail = %q", got)
	}
	cache := newMemoryCache()
	storeOTPEmail(cache, " User@Example.com ", "987654")
	if !verifyOTP(cache, "user@example.com", "987654") {
		t.Fatal("normalized email should verify")
	}
}

func TestExtraFieldsParsing(t *testing.T) {
	fields := extraFields(Preferences{SMSOTPExtraFields: `{"company":"lariv","n":1}`})
	if fields["company"] != "lariv" {
		t.Fatalf("extra fields = %#v", fields)
	}
	if got := extraFields(Preferences{SMSOTPExtraFields: "not json"}); len(got) != 0 {
		t.Fatalf("invalid JSON should yield no fields, got %#v", got)
	}
	if got := extraFields(Preferences{}); len(got) != 0 {
		t.Fatalf("empty setting should yield no fields, got %#v", got)
	}
}

func TestBuildOTPMessageUsesCRLF(t *testing.T) {
	msg := buildOTPMessage("from@example.com", "to@example.com", "code 123456\nthanks")
	if !strings.Contains(msg, "Subject: Your OTP Code\r\n") {
		t.Fatalf("missing subject: %q", msg)
	}
	if strings.Contains(strings.ReplaceAll(msg, "\r\n", ""), "\n") {
		t.Fatalf("bare LF left in message: %q", msg)
	}
}
