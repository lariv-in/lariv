package lib

// TasksConfig is the [tasks] table in config.toml.
type TasksConfig struct {
	// VapidPublicKey is the URL-safe base64 VAPID public key for Web Push.
	VapidPublicKey string `toml:"vapidPublicKey"`
	// VapidPrivateKey is the URL-safe base64 VAPID private key for Web Push.
	VapidPrivateKey string `toml:"vapidPrivateKey"`
	// VapidSubject is the contact URI (typically mailto: or https:) sent in VAPID headers.
	VapidSubject string `toml:"vapidSubject"`
}

// PushSettings is the VAPID material used to sign Web Push messages.
type PushSettings struct {
	// PublicKey is the trimmed URL-safe base64 VAPID public key.
	PublicKey string
	// PrivateKey is the trimmed URL-safe base64 VAPID private key.
	PrivateKey string
	// Subject is the trimmed VAPID subscriber contact URI.
	Subject string
}

// enabled reports whether all three VAPID fields are populated.
func (s PushSettings) enabled() bool {
	return s.PublicKey != "" && s.PrivateKey != "" && s.Subject != ""
}

func settingsFromConfig(cfg *TasksConfig) PushSettings {
	if cfg == nil {
		return PushSettings{}
	}
	return PushSettings{
		PublicKey:  trim(cfg.VapidPublicKey),
		PrivateKey: trim(cfg.VapidPrivateKey),
		Subject:    trim(cfg.VapidSubject),
	}
}

func trim(s string) string {
	i := 0
	j := len(s)
	for i < j && (s[i] == ' ' || s[i] == '\n' || s[i] == '\t' || s[i] == '\r') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\n' || s[j-1] == '\t' || s[j-1] == '\r') {
		j--
	}
	return s[i:j]
}
