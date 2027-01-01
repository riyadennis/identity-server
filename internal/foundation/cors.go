package foundation

import "strings"

// AllowedOriginsEnv is the env variable with a comma-separated list of CORS origins.
const AllowedOriginsEnv = "ALLOWED_ORIGINS"

// AllowedOrigins parses a comma-separated origin list (the ALLOWED_ORIGINS env value).
// Blank entries are dropped. When nothing is left, defaults is returned unchanged.
func AllowedOrigins(value string, defaults []string) []string {
	var origins []string
	for _, origin := range strings.Split(value, ",") {
		origin = strings.TrimSpace(origin)
		if origin != "" {
			origins = append(origins, origin)
		}
	}
	if len(origins) == 0 {
		return defaults
	}

	return origins
}
