package config

import (
	"net/url"
	"slices"
	"strings"
)

const (
	corsOriginsKey = "ALLOWED_ORIGINS"
	anyOrigin      = "*"
)

var originSchemes = map[string]struct{}{
	"http":  {},
	"https": {},
}

func CorsAllowedOrigins() []string {
	candidates := strings.Split(GetEnv(corsOriginsKey, ""), ",")
	origins := make([]string, 0, len(candidates))

	for _, candidate := range candidates {
		origin := strings.TrimRight(strings.TrimSpace(candidate), "/")
		if origin == "" {
			continue
		}

		origins = append(origins, origin)
	}

	return origins
}

func (values *reader) corsOrigins() {
	origins := CorsAllowedOrigins()
	if len(origins) > 1 && slices.Contains(origins, anyOrigin) {
		values.reject(corsOriginsKey, "* cannot be combined with other entries")

		return
	}

	for _, origin := range origins {
		if isOrigin(origin) {
			continue
		}

		values.reject(corsOriginsKey, "each entry must be * or an origin such as https://app.example.com")

		return
	}
}

func isOrigin(candidate string) bool {
	if candidate == anyOrigin {
		return true
	}

	parsed, err := url.Parse(candidate)
	if err != nil {
		return false
	}

	_, knownScheme := originSchemes[parsed.Scheme]
	bare := url.URL{Scheme: parsed.Scheme, Host: parsed.Host}

	exactHost := parsed.Hostname() != "" && !strings.Contains(parsed.Host, anyOrigin)

	return knownScheme && exactHost && bare.String() == candidate
}
