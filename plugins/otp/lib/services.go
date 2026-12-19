package lib

import (
	"context"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
)

// SendEmailFunc sends a plain-text email. Subject handling matches the OTP
// mailer ("Your OTP Code"); callers supply only the recipient and body.
type SendEmailFunc = func(ctx context.Context, to string, body string) error

// service key prefix under the otp namespace.
const servicesKey = "services"

// installServices publishes otp.services.* over core.App.
func installServices(app *core.App) {
	app.SetItem(appSendEmail(app), "otp", servicesKey, "send_email")
}

// appSendEmail requires non-empty recipient and configured SMTP host/from, unlike
// sendEmailOTP which falls back to storing the code without sending.
func appSendEmail(app *core.App) SendEmailFunc {
	return func(ctx context.Context, to string, body string) error {
		to = strings.TrimSpace(to)
		if to == "" {
			return fmt.Errorf("empty recipient address")
		}
		pool, err := dbPool(app)
		if err != nil {
			return err
		}
		prefs, err := loadPreferences(ctx, pool)
		if err != nil {
			return err
		}
		if strings.TrimSpace(prefs.SMTPHost) == "" || strings.TrimSpace(prefs.SMTPFrom) == "" {
			return fmt.Errorf("SMTP is not configured")
		}
		return sendOTPEmail(prefs, to, body)
	}
}
