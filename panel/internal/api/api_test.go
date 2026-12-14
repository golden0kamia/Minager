package api

// Test d'intégration du panel : PostgreSQL réel (MINAGER_TEST_DATABASE_URL),
// listener mTLS réel et faux agent parlant le protocole.
//
//	MINAGER_TEST_DATABASE_URL=postgres://minager:minager@localhost:5433/minager?sslmode=disable go test ./panel/...

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/golden0kamia/minager/internal/enrolltoken"
	"github.com/golden0kamia/minager/internal/protocol"
	"github.com/golden0kamia/minager/panel/internal/auth"
	"github.com/golden0kamia/minager/panel/internal/hub"
	"github.com/golden0kamia/minager/panel/internal/pki"
	"github.com/golden0kamia/minager/panel/internal/store"
	"github.com/golden0kamia/minager/panel/internal/versions"
)

type env struct {
	t        *testing.T
	web      *httptest.Server
	agents   *httptest.Server
	client   *http.Client
	csrf     string
	agentURL string
}

func setup(t *testing.T) *env {
	dbURL := os.Getenv("MINAGER_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("MINAGER_TEST_DATABASE_URL non défini")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	// base propre
	if _, err := st.DB.Exec(ctx, `TRUNCATE servers, enroll_tokens, agents, sessions, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("admin-password-123")
	if _, err := st.CreateUser(ctx, "admin", hash, auth.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	ca, err := pki.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := hub.New(st, log)
	a := &API{Store: st, Hub: h, CA: ca, Versions: versions.New(), Log: log}

	cert, err := ca.ServerCert([]string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	ag := httptest.NewUnstartedServer(a.AgentHandler())
	ag.TLS = a.AgentTLSConfig(cert)
	ag.StartTLS()
	t.Cleanup(ag.Close)
	a.Cfg.AgentURL = ag.URL

	web := httptest.NewServer(a.Handler())
	t.Cleanup(web.Close)
	jar, _ := cookiejar.New(nil)
	return &env{t: t, web: web, agents: ag, client: &http.Client{Jar: jar}, agentURL: ag.URL}
}

func (e *env) do(method, path string, body any, out any) int {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.web.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if e.csrf != "" {
		req.Header.Set("X-CSRF-Token", e.csrf)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func (e *env) login() {
	var res struct{ CSRF string }
	if code := e.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "admin-password-123"}, &res); code != 200 {
		e.t.Fatalf("login: %d", code)
	}
	e.csrf = res.CSRF
}

// fakeAgent s'enrôle avec le jeton puis se connecte en mTLS.
type fakeAgent struct {
	peer *protocol.Peer
	mu   sync.Mutex
	reqs []string
}

func (f *fakeAgent) HandleEvent(string, json.RawMessage) {}
func (f *fakeAgent) HandleRequest(_ context.Context, method string, params json.RawMessage) (any, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, method)
	f.mu.Unlock()
	if method == protocol.MethodServerCreate {
		var spec protocol.ServerSpec
		_ = json.Unmarshal(params, &spec)
		go func() {
			time.Sleep(50 * time.Millisecond)
			_ = f.peer.NotifyWait(protocol.EventServerStatus, protocol.ServerStatus{ID: spec.ID, Status: protocol.StatusStopped})
		}()
	}
	if method == protocol.MethodConsoleTail {
		return protocol.ConsoleTailResult{Lines: []string{"ligne 1"}}, nil
	}
	return nil, nil
}

func enrollFake(t *testing.T, token string) *tls.Config {
	tok, err := enrolltoken.Decode(token)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	csr, _ := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "fake"}}, key)
	body, _ := json.Marshal(protocol.EnrollRequest{Secret: tok.Secret, CSR: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}))})
	c := &http.Client{Transport: &http.Transport{TLSClientConfig: enrolltoken.PinnedTLSConfig(tok.CAFingerprint, "127.0.0.1")}}
	resp, err := c.Post(tok.URL+"/api/agent/enroll", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("enroll: %d %s", resp.StatusCode, b)
	}
	var er protocol.EnrollResponse
	_ = json.NewDecoder(resp.Body).Decode(&er)
	// second usage du même jeton refusé
	resp2, _ := c.Post(tok.URL+"/api/agent/enroll", "application/json", bytes.NewReader(body))
	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("réutilisation du jeton: %d", resp2.StatusCode)
	}
	resp2.Body.Close()

	keyDER, _ := x509.MarshalECPrivateKey(key)
	cert, err := tls.X509KeyPair([]byte(er.Cert), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM([]byte(er.CA))
	return &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{cert}, ServerName: "127.0.0.1"}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("délai dépassé : %s", what)
}

func TestPanelEndToEnd(t *testing.T) {
	e := setup(t)

	// non authentifié
	if code := e.do("GET", "/api/servers", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("sans session: %d", code)
	}
	e.login()

	// CSRF obligatoire
	csrf := e.csrf
	e.csrf = ""
	if code := e.do("POST", "/api/agents", map[string]string{"name": "x"}, nil); code != http.StatusForbidden {
		t.Fatalf("sans CSRF: %d", code)
	}
	e.csrf = csrf

	// machine + jeton
	var created struct{ ID, Token string }
	if code := e.do("POST", "/api/agents", map[string]string{"name": "machine-a"}, &created); code != http.StatusCreated {
		t.Fatalf("create agent: %d", code)
	}
	tlsCfg := enrollFake(t, created.Token)

	// sans certificat client : refusé
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wsURL := "wss://" + strings.TrimPrefix(e.agentURL, "https://") + "/api/agent/ws"
	noCert := tlsCfg.Clone()
	noCert.Certificates = nil
	if _, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: &http.Client{Transport: &http.Transport{TLSClientConfig: noCert}}}); err == nil {
		t.Fatal("connexion agent sans certificat acceptée")
	}

	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: &http.Client{Transport: &http.Transport{TLSClientConfig: tlsCfg}}})
	if err != nil {
		t.Fatal(err)
	}
	fa := &fakeAgent{}
	fa.peer = protocol.NewPeer(conn, fa)
	go fa.peer.Run(ctx)
	_ = fa.peer.NotifyWait(protocol.EventHello, protocol.Hello{ProtocolVersion: 1, Hostname: "host-a", Runtime: "fake"})

	waitFor(t, "agent en ligne", func() bool {
		var agents []struct {
			Hostname string
			Live     struct{ Online bool }
		}
		e.do("GET", "/api/agents", nil, &agents)
		return len(agents) == 1 && agents[0].Live.Online && agents[0].Hostname == "host-a"
	})

	// WebSocket navigateur (cookie de session)
	u := strings.Replace(e.web.URL, "http://", "ws://", 1) + "/api/ws"
	hdr := http.Header{}
	for _, c := range e.client.Jar.Cookies(mustURL(e.web.URL)) {
		hdr.Add("Cookie", c.Name+"="+c.Value)
	}
	bws, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPHeader: hdr})
	if err != nil {
		t.Fatal(err)
	}
	var snap map[string]any
	if err := wsjson.Read(ctx, bws, &snap); err != nil || snap["type"] != "snapshot" {
		t.Fatalf("snapshot: %v %v", snap, err)
	}

	// EULA obligatoire
	body := map[string]any{"agent_id": created.ID, "name": "survie", "type": "paper", "mc_version": "1.21.4", "memory_mb": 2048, "port": 25566}
	if code := e.do("POST", "/api/servers", body, nil); code != http.StatusBadRequest {
		t.Fatalf("sans EULA: %d", code)
	}
	body["accept_eula"] = true
	var srv struct{ ID string }
	if code := e.do("POST", "/api/servers", body, &srv); code != http.StatusCreated {
		t.Fatalf("create server: %d", code)
	}
	// port en double sur la même machine
	body["name"] = "autre"
	if code := e.do("POST", "/api/servers", body, nil); code != http.StatusConflict {
		t.Fatalf("port dupliqué: %d", code)
	}

	waitFor(t, "statut stopped", func() bool {
		var s struct{ Live struct{ Status string } }
		e.do("GET", "/api/servers/"+srv.ID, nil, &s)
		return s.Live.Status == protocol.StatusStopped
	})

	// abonnement console : historique puis ligne live
	// La ligne live n'est émise qu'après réception de l'historique : celui-ci
	// n'est envoyé qu'une fois l'abonnement enregistré côté hub, sinon la
	// ligne peut être diffusée avant l'abonnement et perdue.
	_ = wsjson.Write(ctx, bws, map[string]string{"type": "console.subscribe", "id": srv.ID})
	gotHistory, gotLive := false, false
	rctx, rcancel := context.WithTimeout(ctx, 5*time.Second)
	defer rcancel()
	for !(gotHistory && gotLive) {
		var m map[string]any
		if err := wsjson.Read(rctx, bws, &m); err != nil {
			t.Fatalf("ws: %v (history=%v live=%v)", err, gotHistory, gotLive)
		}
		switch m["type"] {
		case "console.history":
			if !gotHistory {
				gotHistory = true
				_ = fa.peer.NotifyWait(protocol.EventConsoleLine, protocol.ConsoleLine{ID: srv.ID, Line: "live!"})
			}
		case "console.line":
			gotLive = gotLive || m["line"] == "live!"
		}
	}

	if code := e.do("POST", "/api/servers/"+srv.ID+"/start", nil, nil); code != http.StatusNoContent {
		t.Fatalf("start: %d", code)
	}
	if code := e.do("POST", "/api/servers/"+srv.ID+"/command", map[string]string{"command": "say hi"}, nil); code != http.StatusNoContent {
		t.Fatalf("command: %d", code)
	}

	// rôle lecture seule : pas d'action
	if code := e.do("POST", "/api/users", map[string]string{"username": "lecteur", "password": "lecteur-password", "role": "viewer"}, nil); code != http.StatusCreated {
		t.Fatalf("create user: %d", code)
	}
	jar, _ := cookiejar.New(nil)
	viewer := &env{t: t, web: e.web, client: &http.Client{Jar: jar}}
	var vres struct{ CSRF string }
	viewer.do("POST", "/api/auth/login", map[string]string{"username": "lecteur", "password": "lecteur-password"}, &vres)
	viewer.csrf = vres.CSRF
	if code := viewer.do("POST", "/api/servers/"+srv.ID+"/stop", nil, nil); code != http.StatusForbidden {
		t.Fatalf("viewer stop: %d", code)
	}
	if code := viewer.do("GET", "/api/servers", nil, nil); code != http.StatusOK {
		t.Fatalf("viewer list: %d", code)
	}

	// suppression : l'agent ne peut pas être supprimé tant qu'il a des serveurs
	if code := e.do("DELETE", "/api/agents/"+created.ID, nil, nil); code != http.StatusConflict {
		t.Fatalf("delete agent avec serveurs: %d", code)
	}
	if code := e.do("DELETE", "/api/servers/"+srv.ID, nil, nil); code != http.StatusNoContent {
		t.Fatalf("delete server: %d", code)
	}
	fa.mu.Lock()
	reqs := strings.Join(fa.reqs, ",")
	fa.mu.Unlock()
	for _, m := range []string{protocol.MethodServerCreate, protocol.MethodServerStart, protocol.MethodServerCommand, protocol.MethodServerDelete} {
		if !strings.Contains(reqs, m) {
			t.Errorf("l'agent n'a pas reçu %s (reçu: %s)", m, reqs)
		}
	}

	// suppression de l'agent : connexion coupée, certificat refusé ensuite
	if code := e.do("DELETE", "/api/agents/"+created.ID, nil, nil); code != http.StatusNoContent {
		t.Fatalf("delete agent: %d", code)
	}
	select {
	case <-fa.peer.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("connexion agent non coupée")
	}
	if _, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: &http.Client{Transport: &http.Transport{TLSClientConfig: tlsCfg}}}); err == nil {
		t.Fatal("agent supprimé encore accepté")
	}
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}
