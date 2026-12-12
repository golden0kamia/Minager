// Package enrolltoken encode/décode les jetons d'enrôlement à usage unique.
//
// Un jeton contient l'URL du point d'entrée agents du panel, l'empreinte SHA-256
// du certificat de la CA interne (épinglage : l'agent n'a pas encore la CA) et
// un secret aléatoire. Format : "mgr1." + base64url(JSON).
package enrolltoken

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const prefix = "mgr1."

// Token est le contenu d'un jeton d'enrôlement.
type Token struct {
	URL           string `json:"u"` // ex. https://panel.lan:8443
	CAFingerprint string `json:"f"` // hex sha256 du DER de la CA
	Secret        string `json:"s"`
}

// Encode sérialise le jeton.
func (t Token) Encode() string {
	b, _ := json.Marshal(t)
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

// Decode analyse un jeton.
func Decode(s string) (Token, error) {
	var t Token
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, prefix) {
		return t, errors.New("jeton invalide (préfixe)")
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, prefix))
	if err != nil {
		return t, fmt.Errorf("jeton invalide: %w", err)
	}
	if err := json.Unmarshal(b, &t); err != nil {
		return t, fmt.Errorf("jeton invalide: %w", err)
	}
	if t.URL == "" || t.CAFingerprint == "" || t.Secret == "" {
		return t, errors.New("jeton incomplet")
	}
	if _, err := url.Parse(t.URL); err != nil {
		return t, fmt.Errorf("URL du jeton invalide: %w", err)
	}
	return t, nil
}

// Fingerprint renvoie l'empreinte hex SHA-256 d'un certificat DER.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// PinnedTLSConfig renvoie une config TLS qui n'accepte que les serveurs dont la
// chaîne contient la CA d'empreinte fp et dont le certificat est valide pour
// serverName selon cette CA.
func PinnedTLSConfig(fp, serverName string) *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true, // remplacé par la vérification épinglée ci-dessous
		VerifyConnection: func(cs tls.ConnectionState) error {
			var ca *x509.Certificate
			for _, c := range cs.PeerCertificates {
				if strings.EqualFold(Fingerprint(c.Raw), fp) {
					ca = c
					break
				}
			}
			if ca == nil {
				return errors.New("le panel ne présente pas la CA attendue (empreinte différente)")
			}
			if len(cs.PeerCertificates) == 0 {
				return errors.New("aucun certificat serveur")
			}
			roots := x509.NewCertPool()
			roots.AddCert(ca)
			_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{
				Roots:     roots,
				DNSName:   serverName,
				KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			})
			return err
		},
	}
}
