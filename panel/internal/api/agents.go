package api

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"

	"github.com/coder/websocket"

	"github.com/golden0kamia/minager/internal/protocol"
	"github.com/golden0kamia/minager/panel/internal/store"
)

// AgentHandler : routeur du point d'entrée agents (listener TLS dédié).
func (a *API) AgentHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/agent/enroll", a.enroll)
	mux.HandleFunc("GET /api/agent/ws", a.agentWS)
	return mux
}

// AgentTLSConfig : certificat serveur signé par la CA, certificat client
// vérifié s'il est présent (obligatoire pour /api/agent/ws, absent à l'enrôlement).
func (a *API) AgentTLSConfig(cert tls.Certificate) *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.VerifyClientCertIfGiven,
		ClientCAs:    a.CA.Pool(),
	}
}

func (a *API) enroll(w http.ResponseWriter, r *http.Request) {
	if !a.limiter.allow("enroll:" + clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "trop de tentatives"})
		return
	}
	var in protocol.EnrollRequest
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	var certPEM []byte
	agentID, err := a.Store.ConsumeEnrollToken(r.Context(), in.Secret, func(agentID string) (string, error) {
		c, serial, err := a.CA.SignAgentCSR([]byte(in.CSR), agentID)
		certPEM = c
		return serial, err
	})
	if err != nil {
		if errors.Is(err, store.ErrForbidden) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		a.fail(w, r, badRequest("%v", err))
		return
	}
	// un ré-enrôlement remplace le certificat : couper l'ancienne connexion
	a.Hub.Disconnect(agentID)
	a.Log.Info("agent enrôlé", "agent", agentID, "ip", clientIP(r))
	writeJSON(w, http.StatusOK, protocol.EnrollResponse{AgentID: agentID, Cert: string(certPEM), CA: string(a.CA.CertPEM)})
}

func (a *API) agentWS(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "certificat client requis"})
		return
	}
	cert := r.TLS.VerifiedChains[0][0]
	if !hasClientAuth(cert) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "certificat non client"})
		return
	}
	agentID := cert.Subject.CommonName
	ag, err := a.Store.GetAgent(r.Context(), agentID)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "agent inconnu ou supprimé"})
		return
	}
	// seul le dernier certificat émis est accepté (révocation implicite)
	if ag.CertSerial == "" || ag.CertSerial != cert.SerialNumber.Text(16) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "certificat révoqué"})
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // pas de navigateur ici
	if err != nil {
		return
	}
	a.Hub.ServeAgent(r.Context(), agentID, conn)
}

func hasClientAuth(c *x509.Certificate) bool {
	for _, u := range c.ExtKeyUsage {
		if u == x509.ExtKeyUsageClientAuth {
			return true
		}
	}
	return false
}
