package lib

// TasksConfig is the [tasks] table in config.toml.
type TasksConfig struct {
	VapidPublicKey  string `toml:"vapidPublicKey"`
	VapidPrivateKey string `toml:"vapidPrivateKey"`
	VapidSubject    string `toml:"vapidSubject"`
}

// PushSettings is the VAPID material used to sign Web Push messages.
type PushSettings struct {
	PublicKey  string
	PrivateKey string
	Subject    string
}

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
