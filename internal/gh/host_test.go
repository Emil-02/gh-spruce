package gh

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeHost(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"  ", ""},
		{"github.com", "github.com"},
		{"GitHub.com", "github.com"},
		{"api.github.com", "github.com"},
		{"https://github.com/", "github.com"},
		{"ghe.example.com", "ghe.example.com"},
		{"https://GHE.Example.com/some/path", "ghe.example.com"},
		{"http://ghe.example.com", "ghe.example.com"},
		{"ghe.example.com.", "ghe.example.com"},
		{"ghe.example.com:8443", "ghe.example.com:8443"},
		{"octo.ghe.com", "octo.ghe.com"},
		{"api.octo.ghe.com", "octo.ghe.com"},
	}
	for _, c := range cases {
		if got := NormalizeHost(c.in); got != c.want {
			t.Errorf("NormalizeHost(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestResolveHost(t *testing.T) {
	cases := []struct {
		name, flag, env, configured, want string
	}{
		{"nothing set", "", "", "", "github.com"},
		{"configured default", "", "", "github.com", "github.com"},
		{"single logged-in host", "", "", "ghe.example.com", "ghe.example.com"},
		{"configured host is normalized", "", "", "https://GHE.example.com/", "ghe.example.com"},
		{"GH_HOST", "", "env.example.com", "", "env.example.com"},
		{"GH_HOST wins over configured", "", "env.example.com", "cfg.example.com", "env.example.com"},
		{"flag", "flag.example.com", "", "", "flag.example.com"},
		{"flag wins over GH_HOST and configured", "https://Flag.example.com/", "env.example.com", "cfg.example.com", "flag.example.com"},
		{"explicit github.com flag wins", "github.com", "env.example.com", "cfg.example.com", "github.com"},
		{"blank flag falls back to GH_HOST", "  ", "Env.Example.com", "cfg.example.com", "env.example.com"},
		{"blank GH_HOST falls back to configured", "", " ", "cfg.example.com", "cfg.example.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			getenv := func(k string) string {
				if k == "GH_HOST" {
					return c.env
				}
				return ""
			}
			configured := func() (string, string) { return c.configured, "test" }
			if got := resolveHost(c.flag, getenv, configured); got != c.want {
				t.Errorf("resolveHost(%q) with GH_HOST=%q, configured=%q = %q, want %q", c.flag, c.env, c.configured, got, c.want)
			}
		})
	}
}

func TestEndpointURLs(t *testing.T) {
	cases := []struct {
		host, graphql, web string
	}{
		{"", "https://api.github.com/graphql", "https://github.com/octo/app"},
		{"github.com", "https://api.github.com/graphql", "https://github.com/octo/app"},
		{"api.github.com", "https://api.github.com/graphql", "https://github.com/octo/app"},
		{"ghe.example.com", "https://ghe.example.com/api/graphql", "https://ghe.example.com/octo/app"},
		{"https://GHE.example.com/", "https://ghe.example.com/api/graphql", "https://ghe.example.com/octo/app"},
		{"octo.ghe.com", "https://api.octo.ghe.com/graphql", "https://octo.ghe.com/octo/app"},
	}
	for _, c := range cases {
		if got := GraphQLURL(c.host); got != c.graphql {
			t.Errorf("GraphQLURL(%q) = %q, want %q", c.host, got, c.graphql)
		}
		if got := WebURL(c.host, "/octo/app"); got != c.web {
			t.Errorf("WebURL(%q) = %q, want %q", c.host, got, c.web)
		}
	}
}

func TestToken(t *testing.T) {
	all := map[string]string{
		"GH_TOKEN": "gh", "GITHUB_TOKEN": "github",
		"GH_ENTERPRISE_TOKEN": "gh-ent", "GITHUB_ENTERPRISE_TOKEN": "github-ent",
	}
	cases := []struct {
		name, host string
		env        []string // variables taken from all
		token, src string
	}{
		{"dotcom prefers GH_TOKEN", "github.com", []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN"}, "gh", "GH_TOKEN"},
		{"dotcom GITHUB_TOKEN", "github.com", []string{"GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN"}, "github", "GITHUB_TOKEN"},
		{"dotcom ignores enterprise vars", "github.com", []string{"GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}, "stored:github.com", "stored"},
		{"tenancy uses GH_TOKEN", "octo.ghe.com", []string{"GH_TOKEN", "GH_ENTERPRISE_TOKEN"}, "gh", "GH_TOKEN"},
		{"enterprise prefers GH_ENTERPRISE_TOKEN", "ghe.example.com", []string{"GH_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}, "gh-ent", "GH_ENTERPRISE_TOKEN"},
		{"enterprise GITHUB_ENTERPRISE_TOKEN", "ghe.example.com", []string{"GITHUB_ENTERPRISE_TOKEN"}, "github-ent", "GITHUB_ENTERPRISE_TOKEN"},
		{"enterprise ignores dotcom vars", "ghe.example.com", []string{"GH_TOKEN", "GITHUB_TOKEN"}, "stored:ghe.example.com", "stored"},
		{"nothing set", "ghe.example.com", nil, "stored:ghe.example.com", "stored"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := map[string]string{}
			for _, k := range c.env {
				env[k] = all[k]
			}
			stored := func(h string) (string, string) { return "stored:" + h, "stored" }
			tok, src := token(c.host, func(k string) string { return env[k] }, stored)
			if tok != c.token || src != c.src {
				t.Errorf("token(%q) = %q, %q; want %q, %q", c.host, tok, src, c.token, c.src)
			}
		})
	}
}

type recorder struct{ urls []string }

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.urls = append(r.urls, req.URL.String())
	body := `{}`
	if strings.HasSuffix(req.URL.Path, "graphql") {
		body = `{"data":{"viewer":{"login":"octo"}}}`
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func TestClientEndpoints(t *testing.T) {
	cases := []struct {
		host, rest, graphql string
	}{
		{"github.com", "https://api.github.com/user", "https://api.github.com/graphql"},
		{"ghe.example.com", "https://ghe.example.com/api/v3/user", "https://ghe.example.com/api/graphql"},
		{"octo.ghe.com", "https://api.octo.ghe.com/user", "https://api.octo.ghe.com/graphql"},
	}
	for _, c := range cases {
		t.Run(c.host, func(t *testing.T) {
			rec := &recorder{}
			cl, err := New(Options{Host: c.host, Token: "t", Transport: rec})
			if err != nil {
				t.Fatal(err)
			}
			if cl.Host() != c.host {
				t.Errorf("Host() = %q", cl.Host())
			}
			if err := cl.Get(context.Background(), "user", nil); err != nil {
				t.Fatal(err)
			}
			var out any
			if err := cl.GraphQL(context.Background(), "{viewer{login}}", nil, &out); err != nil {
				t.Fatal(err)
			}
			if len(rec.urls) != 2 || rec.urls[0] != c.rest || rec.urls[1] != c.graphql {
				t.Errorf("requests = %v, want [%s %s]", rec.urls, c.rest, c.graphql)
			}
		})
	}
}

func TestNewWithoutToken(t *testing.T) {
	for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"} {
		t.Setenv(k, "")
	}
	t.Setenv("GH_CONFIG_DIR", filepath.Join("testdata", "does-not-exist"))
	t.Setenv("GH_PATH", filepath.Join("testdata", "does-not-exist", "gh"))
	_, err := New(Options{Host: "ghe.example.com", Transport: &recorder{}})
	if !errors.Is(err, ErrNoToken) || !strings.Contains(err.Error(), "ghe.example.com") {
		t.Errorf("err = %v, want ErrNoToken for ghe.example.com", err)
	}
}
