package gh

import (
	"os"
	"strings"

	"github.com/cli/go-gh/v2/pkg/auth"
)

// DefaultHost is used when no host is given and gh has no single logged-in host.
const DefaultHost = "github.com"

// NormalizeHost turns user input such as "https://GHE.example.com/" or
// "api.github.com" into the bare hostname that gh uses ("ghe.example.com",
// "github.com"). It returns "" for empty input.
func NormalizeHost(h string) string {
	h = strings.TrimSpace(h)
	if _, rest, ok := strings.Cut(h, "://"); ok {
		h = rest
	}
	h, _, _ = strings.Cut(h, "/")
	h = strings.TrimSuffix(h, ".")
	if h == "" {
		return ""
	}
	return auth.NormalizeHostname(h)
}

// ConfiguredHost is gh's default host as go-gh resolves it: GH_HOST, else
// the only host logged in through gh, else github.com. The second value is
// where the host came from.
func ConfiguredHost() (string, string) { return auth.DefaultHost() }

// ResolveHost picks the host like gh does: the --hostname flag, then
// GH_HOST, then configured (normally ConfiguredHost), then github.com.
func ResolveHost(flag string, configured func() (string, string)) string {
	return resolveHost(flag, os.Getenv, configured)
}

func resolveHost(flag string, getenv func(string) string, configured func() (string, string)) string {
	if h := NormalizeHost(flag); h != "" {
		return h
	}
	if h := NormalizeHost(getenv("GH_HOST")); h != "" {
		return h
	}
	h, _ := configured()
	if h = NormalizeHost(h); h != "" {
		return h
	}
	return DefaultHost
}

// IsEnterprise reports whether host is a GitHub Enterprise Server instance
// (not github.com, a ghe.com tenancy or github.localhost).
func IsEnterprise(host string) bool { return auth.IsEnterprise(host) }

// GraphQLURL returns the GraphQL endpoint of host.
func GraphQLURL(host string) string {
	host = NormalizeHost(host)
	if host == "" {
		host = DefaultHost
	}
	if IsEnterprise(host) {
		return "https://" + host + "/api/graphql"
	}
	return "https://api." + host + "/graphql"
}

// WebURL returns the browser URL of path (e.g. "owner/repo") on host.
func WebURL(host, path string) string {
	host = NormalizeHost(host)
	if host == "" {
		host = DefaultHost
	}
	return "https://" + host + "/" + strings.TrimPrefix(path, "/")
}

// Token returns an auth token for host and where it came from. GH_TOKEN and
// GITHUB_TOKEN apply to github.com and ghe.com tenancies only;
// GH_ENTERPRISE_TOKEN and GITHUB_ENTERPRISE_TOKEN apply to Enterprise Server
// hosts. Otherwise the token stored by `gh auth login --hostname` is used.
func Token(host string) (string, string) {
	return token(host, os.Getenv, auth.TokenForHost)
}

func token(host string, getenv func(string) string, stored func(string) (string, string)) (string, string) {
	vars := []string{"GH_TOKEN", "GITHUB_TOKEN"}
	if IsEnterprise(host) {
		vars = []string{"GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}
	}
	for _, v := range vars {
		if t := getenv(v); t != "" {
			return t, v
		}
	}
	return stored(host)
}
