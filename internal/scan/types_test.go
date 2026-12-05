package scan

import "testing"

func TestRepoHostAndHTMLURL(t *testing.T) {
	cases := []struct{ url, host, html string }{
		{"", "github.com", "https://github.com/octo/app"},
		{"https://github.com/octo/app", "github.com", "https://github.com/octo/app"},
		{"https://GHE.example.com/octo/app/", "ghe.example.com", "https://GHE.example.com/octo/app"},
		{"https://octo.ghe.com/octo/app", "octo.ghe.com", "https://octo.ghe.com/octo/app"},
	}
	for _, c := range cases {
		r := &Repo{Owner: "octo", Name: "app", FullName: "octo/app", URL: c.url}
		if got := r.Host(); got != c.host {
			t.Errorf("Host(%q) = %q, want %q", c.url, got, c.host)
		}
		if got := r.HTMLURL(); got != c.html {
			t.Errorf("HTMLURL(%q) = %q, want %q", c.url, got, c.html)
		}
	}
}
