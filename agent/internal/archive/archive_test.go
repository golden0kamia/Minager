package archive

import (
	"archive/tar"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestRoundTrip(t *testing.T) {
	src := t.TempDir()
	files := map[string]string{
		"server.properties":      "motd=x\n",
		"world/level.dat":        "level",
		"world/region/r.0.0.mca": string(make([]byte, 100000)),
		"logs/latest.log":        "log",
	}
	for p, c := range files {
		full := filepath.Join(src, p)
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Symlink("/etc/passwd", filepath.Join(src, "lien"))

	dest := filepath.Join(t.TempDir(), "b.tar.zst")
	skip := func(rel string, d fs.DirEntry) bool { return rel == "logs" }
	if err := Create(context.Background(), src, dest, skip); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("fichier temporaire restant")
	}

	out := filepath.Join(t.TempDir(), "restore")
	if err := Extract(context.Background(), dest, out); err != nil {
		t.Fatal(err)
	}
	for p, c := range files {
		b, err := os.ReadFile(filepath.Join(out, p))
		if p == "logs/latest.log" {
			if err == nil {
				t.Error("dossier exclu restauré")
			}
			continue
		}
		if err != nil || string(b) != c {
			t.Errorf("%s : %v", p, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(out, "lien")); err == nil {
		t.Error("lien symbolique archivé")
	}
}

func TestExtractRejectsTraversal(t *testing.T) {
	p := filepath.Join(t.TempDir(), "evil.tar.zst")
	f, _ := os.Create(p)
	zw, _ := zstd.NewWriter(f)
	tw := tar.NewWriter(zw)
	_ = tw.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("x"))
	_ = tw.Close()
	_ = zw.Close()
	_ = f.Close()
	if err := Extract(context.Background(), p, filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatal("entrée ../ acceptée")
	}
}
