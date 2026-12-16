package files

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/golden0kamia/minager/internal/protocol"
)

func TestClean(t *testing.T) {
	cases := map[string]string{
		"":                 ".",
		"/":                ".",
		"plugins":          "plugins",
		"/plugins/x.jar":   "plugins/x.jar",
		"../../etc/passwd": "etc/passwd",
		`world\level.dat`:  "world/level.dat",
		"a/./b/../c":       "a/c",
	}
	for in, want := range cases {
		got, err := Clean(in)
		if err != nil || got != want {
			t.Errorf("Clean(%q) = %q, %v ; attendu %q", in, got, err, want)
		}
	}
	for _, bad := range []string{".minager-console", "x/.f.minager-upload-abc"} {
		if _, err := Clean(bad); err == nil {
			t.Errorf("Clean(%q) accepté", bad)
		}
	}
}

func TestOperations(t *testing.T) {
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(dir, "server.properties"), []byte("motd=x\n"), 0o644))
	must(os.WriteFile(filepath.Join(dir, ".minager-console"), nil, 0o600))
	must(Mkdir(dir, "plugins/conf"))

	// envoi en deux blocs : invisible tant qu'il n'est pas terminé
	must(Write(dir, protocol.FileWriteParams{Path: "plugins/a.jar", Upload: "u1", Offset: 0, Data: []byte("abc")}))
	l, err := List(dir, "plugins")
	must(err)
	if len(l.Entries) != 1 || l.Entries[0].Name != "conf" {
		t.Fatalf("envoi partiel visible : %+v", l.Entries)
	}
	if err := Write(dir, protocol.FileWriteParams{Path: "plugins/a.jar", Upload: "u1", Offset: 10, Data: []byte("x")}); err == nil {
		t.Fatal("bloc hors séquence accepté")
	}
	must(Write(dir, protocol.FileWriteParams{Path: "plugins/a.jar", Upload: "u2", Offset: 0, Data: []byte("abc")}))
	must(Write(dir, protocol.FileWriteParams{Path: "plugins/a.jar", Upload: "u2", Offset: 3, Data: []byte("def"), Done: true}))
	c, err := Read(dir, "plugins/a.jar", 0, 0)
	must(err)
	if string(c.Data) != "abcdef" || !c.EOF || c.Size != 6 {
		t.Fatalf("lecture : %+v", c)
	}
	c, _ = Read(dir, "plugins/a.jar", 2, 2)
	if string(c.Data) != "cd" || c.EOF {
		t.Fatalf("lecture partielle : %+v", c)
	}

	// racine : dossiers d'abord, fichier interne caché
	l, err = List(dir, "/")
	must(err)
	var names []string
	for _, e := range l.Entries {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "plugins,server.properties" {
		t.Fatalf("liste : %v", names)
	}

	// pas d'évasion par lien symbolique
	outside := t.TempDir()
	must(os.WriteFile(filepath.Join(outside, "secret"), []byte("s"), 0o600))
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "lien")); err == nil {
		if _, err := Read(dir, "lien", 0, 0); err == nil {
			t.Fatal("lien symbolique hors du dossier suivi")
		}
	}

	must(Rename(dir, "plugins/a.jar", "plugins/a.jar.disabled"))
	if err := Rename(dir, "server.properties", "plugins/a.jar.disabled"); err == nil {
		t.Fatal("écrasement accepté")
	}
	if err := Delete(dir, "/"); err == nil {
		t.Fatal("suppression de la racine acceptée")
	}
	must(Delete(dir, "plugins"))
	if _, err := os.Stat(filepath.Join(dir, "plugins")); !os.IsNotExist(err) {
		t.Fatal("dossier non supprimé")
	}
}
