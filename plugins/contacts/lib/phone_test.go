package lib

import "testing"

func TestPhoneLinksAndMailtoHref(t *testing.T) {
	tel, wa := PhoneLinks("9876543210")
	if tel != "tel:+919876543210" {
		t.Errorf("tel = %q, want tel:+919876543210", tel)
	}
	if wa != "https://wa.me/919876543210" {
		t.Errorf("wa = %q, want https://wa.me/919876543210", wa)
	}

	if telEmpty, waEmpty := PhoneLinks("   "); telEmpty != "" || waEmpty != "" {
		t.Errorf("empty PhoneLinks = (%q, %q), want empty", telEmpty, waEmpty)
	}
	if telBad, waBad := PhoneLinks("not-a-phone"); telBad != "" || waBad != "" {
		t.Errorf("invalid PhoneLinks = (%q, %q), want empty", telBad, waBad)
	}

	if got := MailtoHref("  ada@example.com "); got != "mailto:ada@example.com" {
		t.Errorf("MailtoHref = %q, want mailto:ada@example.com", got)
	}
	if got := MailtoHref(""); got != "" {
		t.Errorf("MailtoHref empty = %q, want empty", got)
	}
	if got := MailtoHref("not-an-email"); got != "" {
		t.Errorf("MailtoHref invalid = %q, want empty", got)
	}
}
