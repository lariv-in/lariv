package lib

// The self_updater plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	config.self_updater   *Config, filled by lariv.config from [self_updater] in config.toml.
//	routes                route registry, set by lariv.http_server.
//
// Published:
//
//	config.self_updater   *Config defaults (empty publicKey) before config.toml is read.
//	routes                "POST /self_updater", mounted as self_updater.update.
const busNamespace = "self_updater"
