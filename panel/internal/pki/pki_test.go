package pki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golden0kamia/minager/internal/enrolltoken"
)

func TestTokenRoundTrip(t *testing.T) {
	tok := enrolltoken.Token{URL: "https://panel.lan:8443", CAFingerprint: "abcd", Secret: "s3cr3t"}
	got, err := enrolltoken.Decode(tok.Encode())
	if err != nil || got != tok {
		t.Fatalf("Decode = %+v, %v", got, err)
	}
	if _, err := enrolltoken.Decode("mgr1.!!"); err == nil {
		t.Fatal("jeton invalide accepté")
	}
}

func TestCALoadOrCreateIsStable(t *testing.T) {
	dir := t.TempDir()
	a, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if a.Fingerprint() != b.Fingerprint() {
		t.Fatal("la CA a changé au rechargement")
	}
}

func newCSR(t *testing.T) []byte {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "x"}}, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})
}

func TestSignAgentCSRForcesCN(t *testing.T) {
	ca, _ := LoadOrCreate(t.TempDir())
	certPEM, serial, err := ca.SignAgentCSR(newCSR(t), "agent-42")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := pem.Decode(certPEM)
	c, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if c.Subject.CommonName != "agent-42" || c.SerialNumber.Text(16) != serial {
		t.Fatalf("CN=%s serial=%s", c.Subject.CommonName, c.SerialNumber.Text(16))
	}
	if _, err := c.Verify(x509.VerifyOptions{Roots: ca.Pool(), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		t.Fatal(err)
	}
}

// L'agent doit accepter le panel dont la CA correspond à l'empreinte du jeton,
// et refuser tout autre serveur.
func TestPinnedTLS(t *testing.T) {
	ca, _ := LoadOrCreate(t.TempDir())
	other, _ := LoadOrCreate(t.TempDir())
	cert, err := ca.ServerCert([]string{"127.0.0.1", "localhost"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") }))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	defer srv.Close()
	host, _, _ := net.SplitHostPort(srv.Listener.Addr().String())

	get := func(fp string) error {
		c := &http.Client{Transport: &http.Transport{TLSClientConfig: enrolltoken.PinnedTLSConfig(fp, host)}}
		resp, err := c.Get(srv.URL)
		if err == nil {
			resp.Body.Close()
		}
		return err
	}
	if err := get(ca.Fingerprint()); err != nil {
		t.Fatalf("bonne empreinte refusée: %v", err)
	}
	if err := get(other.Fingerprint()); err == nil {
		t.Fatal("mauvaise empreinte acceptée")
	}
}
