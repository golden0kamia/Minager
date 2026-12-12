package runtime

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestPodmanConsoleFIFO vérifie sur un vrai Podman (rootless) que plusieurs
// commandes successives arrivent sur l'entrée standard du conteneur : la
// console ne doit jamais recevoir EOF entre deux envois.
// Activé par MINAGER_TEST_PODMAN=1 (socket : MINAGER_PODMAN_SOCKET ou
// $XDG_RUNTIME_DIR/podman/podman.sock).
func TestPodmanConsoleFIFO(t *testing.T) {
	if os.Getenv("MINAGER_TEST_PODMAN") != "1" {
		t.Skip("MINAGER_TEST_PODMAN=1 non défini")
	}
	sock := os.Getenv("MINAGER_PODMAN_SOCKET")
	if sock == "" {
		sock = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "podman", "podman.sock")
	}
	p := NewPodman(sock, "127.0.0.1", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	const id = "test-console-fifo"
	const image = "docker.io/library/alpine:latest"
	dir := t.TempDir()
	if err := p.pull(ctx, image); err != nil {
		t.Fatal(err)
	}
	_ = p.Remove(ctx, id)
	t.Cleanup(func() { _ = p.Remove(context.Background(), id) })
	if err := ensureFIFO(filepath.Join(dir, ConsoleFIFO)); err != nil {
		t.Fatal(err)
	}
	script := `while read l; do echo "got:$l"; done; echo EOF`
	err := p.simple(ctx, http.MethodPost, "/containers/create", nil, map[string]any{
		"name":     ContainerName(id),
		"image":    image,
		"command":  consoleWrapper([]string{"sh", "-c", script}),
		"work_dir": "/data",
		"mounts":   []map[string]any{{"destination": "/data", "type": "bind", "source": dir, "options": []string{"rbind"}}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.simple(ctx, http.MethodPost, "/containers/"+ContainerName(id)+"/start", nil, nil, nil); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var lines []string
	fctx, fcancel := context.WithCancel(ctx)
	defer fcancel()
	go p.Follow(fctx, id, FollowOpts{Tail: 100}, func(l string) {
		mu.Lock()
		lines = append(lines, l)
		mu.Unlock()
	})

	want := []string{"un", "deux", "trois"}
	for _, w := range want {
		if err := p.SendLine(ctx, id, dir, w); err != nil {
			t.Fatalf("SendLine(%q): %v", w, err)
		}
	}
	ok := pollUntil(ctx, 15*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(lines) >= len(want)
	})
	mu.Lock()
	got := strings.Join(lines, "|")
	mu.Unlock()
	if !ok || got != "got:un|got:deux|got:trois" {
		t.Fatalf("sortie = %q", got)
	}
	st, err := p.State(ctx, id)
	if err != nil || !st.Running {
		t.Fatalf("le conteneur doit tourner encore : %+v %v", st, err)
	}

	// arrêt : plus de lecteur → SendLine échoue proprement
	if err := p.Kill(ctx, id); err != nil {
		t.Fatal(err)
	}
	pollUntil(ctx, 10*time.Second, func() bool { s, _ := p.State(ctx, id); return !s.Running })
	if err := p.SendLine(ctx, id, dir, "x"); err == nil {
		t.Fatal("SendLine doit échouer quand le serveur ne tourne pas")
	}
}
