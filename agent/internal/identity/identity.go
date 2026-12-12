// Package identity gère l'identité mTLS de l'agent (enrôlement + chargement).
package identity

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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/golden0kamia/minager/internal/enrolltoken"
	"github.com/golden0kamia/minager/internal/protocol"
)

const (
	keyFile  = "agent.key"
	certFile = "agent.crt"
	caFile   = "ca.crt"
	metaFile = "agent.json"
)

// Identity : tout ce qu'il faut pour se connecter au panel.
type Identity struct {
	AgentID  string `json:"agent_id"`
	PanelURL string `json:"panel_url"`

	TLS *tls.Config `json:"-"`
}

// Enroll échange le jeton contre un certificat et l'enregistre dans dataDir.
func Enroll(ctx context.Context, token, dataDir string) (*Identity, error) {
	t, err := enrolltoken.Decode(token)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(t.URL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" {
		return nil, errors.New("l'URL du panel doit être en https")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	host, _ := os.Hostname()
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: host},
	}, key)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(protocol.EnrollRequest{
		Secret: t.Secret,
		CSR:    string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER})),
	})
	client := &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{TLSClientConfig: enrolltoken.PinnedTLSConfig(t.CAFingerprint, u.Hostname())},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(t.URL, "/")+"/api/agent/enroll", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("enrôlement: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("enrôlement refusé (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var er protocol.EnrollResponse
	if err := json.Unmarshal(b, &er); err != nil {
		return nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{
		keyFile:  pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
		certFile: []byte(er.Cert),
		caFile:   []byte(er.CA),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dataDir, name), content, 0o600); err != nil {
			return nil, err
		}
	}
	id := &Identity{AgentID: er.AgentID, PanelURL: strings.TrimRight(t.URL, "/")}
	meta, _ := json.MarshalIndent(id, "", "  ")
	if err := os.WriteFile(filepath.Join(dataDir, metaFile), meta, 0o600); err != nil {
		return nil, err
	}
	return Load(dataDir)
}

// Load relit l'identité depuis dataDir.
func Load(dataDir string) (*Identity, error) {
	meta, err := os.ReadFile(filepath.Join(dataDir, metaFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("agent non enrôlé : lancer d'abord `minager-agent enroll --token …`")
		}
		return nil, err
	}
	var id Identity
	if err := json.Unmarshal(meta, &id); err != nil {
		return nil, err
	}
	cert, err := tls.LoadX509KeyPair(filepath.Join(dataDir, certFile), filepath.Join(dataDir, keyFile))
	if err != nil {
		return nil, err
	}
	caPEM, err := os.ReadFile(filepath.Join(dataDir, caFile))
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("CA invalide")
	}
	u, err := url.Parse(id.PanelURL)
	if err != nil {
		return nil, err
	}
	id.TLS = &tls.Config{
		MinVersion:   tls.VersionTLS12,
		RootCAs:      pool,
		Certificates: []tls.Certificate{cert},
		ServerName:   u.Hostname(),
	}
	return &id, nil
}
