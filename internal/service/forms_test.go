package service

import (
	"slices"
	"testing"

	"github.com/pm6422/luix-scheduler/internal/auth"
)

func TestParseProjectGroups(t *testing.T) {
	for raw, want := range map[string][]string{
		"":                              {},
		" , ，\n":                        {},
		"Data Team":                     {"Data Team"},
		"Data Team, billing，ops\r\nweb": {"Data Team", "billing", "ops", "web"},
		"a, b,a ,b":                     {"a", "b"},
	} {
		if got := parseProjectGroups(raw); got == nil || !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", raw, got, want)
		}
	}
}

func TestSSHKeyPassphrase(t *testing.T) {
	prev := &auth.CredentialConfig{Username: "root", PrivateKey: "old", Passphrase: "secret"}
	for _, c := range []struct{ key, pass, wantKey, wantPass string }{
		{"", "", "old", "secret"},
		{"", "changed", "old", "changed"},
		{"new", "", "new", ""},
		{"new", "own", "new", "own"},
	} {
		cfg, err := buildCredentialConfig(CredentialForm{
			AuthType: "SSH_PRIVATE_KEY", Username: "root", PrivateKey: c.key, Passphrase: c.pass,
		}, prev)
		if err != nil || cfg.PrivateKey != c.wantKey || cfg.Passphrase != c.wantPass {
			t.Errorf("%+v: got key %q, passphrase %q, %v", c, cfg.PrivateKey, cfg.Passphrase, err)
		}
	}
}
