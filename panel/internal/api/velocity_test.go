package api

import (
	"testing"

	"github.com/golden0kamia/minager/panel/internal/store"
)

func TestProxyName(t *testing.T) {
	used := map[string]bool{}
	cases := []struct{ in, want string }{
		{"Survie", "survie"},
		{"Survie", "survie-2"},
		{"Créatif 1.21 !", "creatif-1-21"},
		{"try", "serveur"},
		{"***", "serveur-2"},
		{"Un nom vraiment très très long pour Velocity", "un-nom-vraiment-tres-tres-lo"},
	}
	for _, c := range cases {
		if got := proxyName(c.in, used); got != c.want {
			t.Errorf("proxyName(%q) = %q, attendu %q", c.in, got, c.want)
		}
	}
}

func TestBackendAddress(t *testing.T) {
	local := store.Agent{ID: "a", Name: "alpha", Hostname: "alpha.lan", BindAddr: "127.0.0.1"}
	private := store.Agent{ID: "b", Name: "beta", Hostname: "beta.lan", BindAddr: "10.0.0.11"}
	old := store.Agent{ID: "c", Name: "gamma"} // agent antérieur : pas de bind_addr
	cases := []struct {
		proxy string
		ag    store.Agent
		want  string
	}{
		{"a", local, "127.0.0.1:25566"},
		{"b", local, "alpha.lan:25566"},
		{"a", private, "10.0.0.11:25566"},
		{"b", private, "10.0.0.11:25566"},
		{"a", old, "gamma:25566"},
		{"c", old, "127.0.0.1:25566"},
		{"a", store.Agent{ID: "d", BindAddr: "fd00::2"}, "[fd00::2]:25566"},
	}
	for _, c := range cases {
		if got := backendAddress(c.proxy, c.ag, 25566); got != c.want {
			t.Errorf("backendAddress(%s, %+v) = %q, attendu %q", c.proxy, c.ag, got, c.want)
		}
	}
}
