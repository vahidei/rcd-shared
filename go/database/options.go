package database

// Option is a function that modifies a database initialization configuration.
// This is for future extensibility (e.g., adding hooks, middleware, custom configurations).
type Option func(*initConfig)

// initConfig holds internal configuration used during database initialization.
// This structure allows for future extensibility without changing the public API.
type initConfig struct {
	// Additional options can be added here in the future
	// without affecting the public New() function signature.
}

// applyOptions applies all options to the initialization config.
func applyOptions(opts ...Option) *initConfig {
	cfg := &initConfig{}
	for _, opt := range opts {
		opt(cfg)
	}
	return cfg
}
