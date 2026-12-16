package props

import (
	"strings"
	"testing"
)

func TestParseUpdate(t *testing.T) {
	in := "#Minecraft server properties\n" +
		"motd=A Minecraft Server \\u00A7aVert\n" +
		"max-players=20\n" +
		"level-seed=\n" +
		"pvp = true\n"
	keys, v := Parse([]byte(in))
	if strings.Join(keys, ",") != "motd,max-players,level-seed,pvp" {
		t.Fatalf("clés : %v", keys)
	}
	if v["motd"] != "A Minecraft Server §aVert" || v["pvp"] != "true" || v["level-seed"] != "" {
		t.Fatalf("valeurs : %#v", v)
	}

	out, err := Update([]byte(in), map[string]string{"max-players": "50", "motd": "Héhé 😀", "white-list": "true"})
	if err != nil {
		t.Fatal(err)
	}
	want := "#Minecraft server properties\n" +
		"motd=H\\u00E9h\\u00E9 \\uD83D\\uDE00\n" +
		"max-players=50\n" +
		"level-seed=\n" +
		"pvp = true\n" +
		"white-list=true\n"
	if string(out) != want {
		t.Fatalf("résultat :\n%s\nattendu :\n%s", out, want)
	}
	_, v = Parse(out)
	if v["motd"] != "Héhé 😀" {
		t.Fatalf("aller-retour : %q", v["motd"])
	}
	if _, err := Update(nil, map[string]string{"bad key": "x"}); err == nil {
		t.Fatal("clé invalide acceptée")
	}
}
