package v1alpha1

import (
	"strings"
	"testing"
)

func TestValidateProxyURL(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"empty is allowed", "", false},
		{"valid https with port and path", "https://proxy.example.com:8443/healthz", false},
		{"valid http", "http://my-proxy.com", false},
		{"strvals sibling override injection", "v,global.images.connection=ATTACKER_IMG", true},
		{"strvals injection smuggled in path", "https://h/,global.images.connection=X", true},
		{"yaml scalar breakout", "x\"\n- name: EVIL", true},
		{"missing scheme", "proxy.example", true},
		{"wrong scheme", "ftp://host", true},
		{"space in url", "https://host with space", true},
		{"carriage return", "https://host\r\nX: 1", true},
		{"query string rejected (= is banned)", "https://proxy.example.com/path?region=eu", true},
		{"question mark alone rejected (pattern no longer admits ?)", "https://proxy.example.com/path?x", true},
		{"ampersand in path rejected (query support not admitted)", "https://host/a&b", true},
		{"over max length", "https://" + strings.Repeat("a", ProxyURLMaxLength) + ".com", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateProxyURL(c.in)
			if c.wantErr && err == nil {
				t.Fatalf("ValidateProxyURL(%q) = nil, want error", c.in)
			}
			if !c.wantErr && err != nil {
				t.Fatalf("ValidateProxyURL(%q) = %v, want nil", c.in, err)
			}
		})
	}
}

func TestValidateProxyLocationID(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"empty is allowed", "", false},
		{"valid region", "eu-central-1", false},
		{"valid with dot and underscore", "loc.id_1", false},
		{"comma metachar", "a,b", true},
		{"equals metachar", "a=b", true},
		{"quote metachar", "a\"b", true},
		{"newline", "a\nb", true},
		{"crlf header injection", "eu\r\nX-Evil: 1", true},
		{"over max length", strings.Repeat("a", ProxyLocationIDMaxLength+1), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateProxyLocationID(c.in)
			if c.wantErr && err == nil {
				t.Fatalf("ValidateProxyLocationID(%q) = nil, want error", c.in)
			}
			if !c.wantErr && err != nil {
				t.Fatalf("ValidateProxyLocationID(%q) = %v, want nil", c.in, err)
			}
		})
	}
}
