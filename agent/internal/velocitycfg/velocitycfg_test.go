package velocitycfg

import (
	"strings"
	"testing"

	"github.com/golden0kamia/minager/internal/protocol"
)

func TestDefault(t *testing.T) {
	b := Default("0.0.0.0:25577", `Mon "réseau"`)
	c, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if c.Bind != "0.0.0.0:25577" || c.MOTD != `Mon "réseau"` || c.ForwardingMode != protocol.ForwardingModern || !c.OnlineMode {
		t.Fatalf("config inattendue : %+v", c)
	}
	if len(c.Servers) != 0 || len(c.Try) != 0 || len(c.ForcedHosts) != 0 {
		t.Fatalf("serveurs d'exemple conservés : %+v", c)
	}
	s := string(b)
	for _, keep := range []string{"config-version = \"2.7\"", "[advanced]", "compression-threshold = 256", "# Configure your servers here."} {
		if !strings.Contains(s, keep) {
			t.Errorf("%q perdu", keep)
		}
	}
	if strings.Contains(s, "lobby") {
		t.Error("serveurs d'exemple encore présents")
	}
}

func TestParseDefaultOrder(t *testing.T) {
	c, err := Parse(defaultTOML)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range c.Servers {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "lobby,factions,minigames" || strings.Join(c.Try, ",") != "lobby" {
		t.Fatalf("ordre : %v try %v", names, c.Try)
	}
	if len(c.ForcedHosts) != 3 || c.ForcedHosts[0].Host != "lobby.example.com" || c.ForcedHosts[0].Servers[0] != "lobby" {
		t.Fatalf("forced hosts : %+v", c.ForcedHosts)
	}
	if c.ForwardingMode != "none" || c.PingPassthrough != "disabled" {
		t.Fatalf("modes : %+v", c)
	}
}

func TestUpdateRoundTrip(t *testing.T) {
	in := protocol.VelocityConfig{
		MOTD: "<green>Salut", ShowMaxPlayers: 42, OnlineMode: false, ForwardingMode: "MODERN", PingPassthrough: "description",
		Servers:     []protocol.VelocityServer{{Name: "survie", Address: "10.0.0.10:25566"}, {Name: "lobby", Address: "host.example:25565"}},
		Try:         []string{"lobby", "survie", "lobby"},
		ForcedHosts: []protocol.ForcedHost{{Host: "Survie.Example.com", Servers: []string{"survie"}}},
	}
	crlf := []byte(strings.ReplaceAll(string(defaultTOML), "\n", "\r\n"))
	out, err := Update(crlf, in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(out), "\r\n") != strings.Count(string(out), "\n") {
		t.Error("fins de ligne CRLF non conservées")
	}
	c, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if c.Bind != "0.0.0.0:25565" {
		t.Errorf("bind modifié : %q", c.Bind)
	}
	if c.MOTD != "<green>Salut" || c.ShowMaxPlayers != 42 || c.OnlineMode || c.ForwardingMode != "modern" || c.PingPassthrough != "description" {
		t.Errorf("réglages : %+v", c)
	}
	if len(c.Servers) != 2 || c.Servers[0].Name != "survie" || c.Servers[1].Address != "host.example:25565" {
		t.Errorf("serveurs : %+v", c.Servers)
	}
	if strings.Join(c.Try, ",") != "lobby,survie" {
		t.Errorf("try : %v", c.Try)
	}
	if len(c.ForcedHosts) != 1 || c.ForcedHosts[0].Host != "survie.example.com" {
		t.Errorf("forced hosts : %+v", c.ForcedHosts)
	}
	if !strings.Contains(string(out), "player-info-forwarding-mode = \"MODERN\"") {
		t.Error("mode non écrit en majuscules")
	}
	// idempotent
	again, err := Update(out, c)
	if err != nil || string(again) != string(out) {
		t.Errorf("deuxième écriture différente (err %v)", err)
	}
}

func TestValidate(t *testing.T) {
	base := func() protocol.VelocityConfig {
		return protocol.VelocityConfig{ForwardingMode: "none", PingPassthrough: "disabled",
			Servers: []protocol.VelocityServer{{Name: "a", Address: "127.0.0.1:25566"}}}
	}
	cases := map[string]func(*protocol.VelocityConfig){
		"nom":     func(c *protocol.VelocityConfig) { c.Servers[0].Name = "a b" },
		"try nom": func(c *protocol.VelocityConfig) { c.Servers[0].Name = "try" },
		"adresse": func(c *protocol.VelocityConfig) { c.Servers[0].Address = "127.0.0.1" },
		"port":    func(c *protocol.VelocityConfig) { c.Servers[0].Address = "127.0.0.1:70000" },
		"doublon": func(c *protocol.VelocityConfig) {
			c.Servers = append(c.Servers, protocol.VelocityServer{Name: "A", Address: "x:1"})
		},
		"try": func(c *protocol.VelocityConfig) { c.Try = []string{"b"} },
		"forced": func(c *protocol.VelocityConfig) {
			c.ForcedHosts = []protocol.ForcedHost{{Host: "x.fr", Servers: []string{"b"}}}
		},
		"forced vide": func(c *protocol.VelocityConfig) { c.ForcedHosts = []protocol.ForcedHost{{Host: "x.fr"}} },
		"motd":        func(c *protocol.VelocityConfig) { c.MOTD = "a\nb" },
		"mode":        func(c *protocol.VelocityConfig) { c.ForwardingMode = "magic" },
		"injection":   func(c *protocol.VelocityConfig) { c.Servers[0].Address = "a\"\n[x]:1" },
	}
	for name, mut := range cases {
		c := base()
		mut(&c)
		if err := Validate(&c); err == nil {
			t.Errorf("%s : erreur attendue", name)
		}
	}
	c := base()
	if err := Validate(&c); err != nil {
		t.Fatal(err)
	}
}

func TestSetBind(t *testing.T) {
	out, err := SetBind(defaultTOML, "0.0.0.0:25600")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := Parse(out)
	if c.Bind != "0.0.0.0:25600" || len(c.Servers) != 3 {
		t.Fatalf("%+v", c)
	}
	if _, err := SetBind(defaultTOML, "nope"); err == nil {
		t.Fatal("bind invalide accepté")
	}
}

func TestPaperGlobal(t *testing.T) {
	// fichier absent : bloc minimal
	got := string(PaperGlobal(nil, true, true, "s3cr'et"))
	want := "proxies:\n  velocity:\n    enabled: true\n    online-mode: true\n    secret: 's3cr''et'\n"
	if got != want {
		t.Fatalf("fichier minimal :\n%s", got)
	}
	// fichier de Paper : seules les clés du bloc velocity changent
	paper := `_version: 29
chunk-loading-basic:
  player-max-chunk-generate-rate: -1.0
proxies:
  bungee-cord:
    online-mode: true
  proxy-protocol: false
  velocity:
    enabled: false
    online-mode: false
    secret: ''
scoreboards:
  save-empty-scoreboard-teams: true
`
	got = string(PaperGlobal([]byte(paper), true, true, "abc"))
	want = strings.Replace(paper, "    enabled: false\n    online-mode: false\n    secret: ''", "    enabled: true\n    online-mode: true\n    secret: 'abc'", 1)
	if got != want {
		t.Fatalf("modification :\n%s", got)
	}
	// bloc velocity absent
	noVel := "proxies:\n  proxy-protocol: false\nother: 1\n"
	got = string(PaperGlobal([]byte(noVel), false, true, "x"))
	want = "proxies:\n  velocity:\n    enabled: false\n    online-mode: true\n    secret: 'x'\n  proxy-protocol: false\nother: 1\n"
	if got != want {
		t.Fatalf("ajout :\n%s", got)
	}
}

func TestFabricProxyLite(t *testing.T) {
	got := string(FabricProxyLite(nil, true, "abc"))
	if !strings.Contains(got, `secret = "abc"`) || !strings.Contains(got, "hackOnlineMode = true") {
		t.Fatalf("%s", got)
	}
	got = string(FabricProxyLite([]byte("hackOnlineMode = true\nsecret = \"old\"\nfoo = 1\n"), false, "new"))
	if got != "hackOnlineMode = false\nsecret = \"new\"\nfoo = 1\n" {
		t.Fatalf("%s", got)
	}
}
