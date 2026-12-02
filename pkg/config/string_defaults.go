package config

import "os"

// StringOrEnv prefers a configured value, then an environment variable, then a default.
func StringOrEnv(value, environment, fallback string) string {
	if value != "" {
		return value
	}
	value = os.Getenv(environment)
	if value == "" {
		value = fallback
	}
	return value
}
