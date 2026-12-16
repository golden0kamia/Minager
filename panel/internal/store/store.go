// Package store : accès PostgreSQL du panel.
package store

import (
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/golden0kamia/minager/internal/protocol"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Erreurs métier.
var (
	ErrNotFound  = errors.New("introuvable")
	ErrConflict  = errors.New("conflit")
	ErrForbidden = errors.New("refusé")
)

// Store encapsule le pool de connexions.
type Store struct {
	DB *pgxpool.Pool
}

// Open se connecte et applique les migrations.
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connexion PostgreSQL: %w", err)
	}
	s := &Store{DB: pool}
	if err := s.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

// Close ferme le pool.
func (s *Store) Close() { s.DB.Close() }

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.DB.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		var exists bool
		if err := s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name=$1)`, name).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		sql, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO schema_migrations(name) VALUES ($1)`, name)
			return err
		})
		if err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

// HashToken : empreinte stockée pour les jetons/sessions (jamais le secret brut).
func HashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return fmt.Errorf("%w: %s", ErrConflict, constraintMsg(pg.ConstraintName))
	}
	if errors.As(err, &pg) && pg.Code == "23503" {
		return fmt.Errorf("%w: élément encore référencé", ErrConflict)
	}
	return err
}

func constraintMsg(c string) string {
	switch {
	case strings.Contains(c, "username"):
		return "nom d'utilisateur déjà pris"
	case strings.Contains(c, "agent_id_port"):
		return "port déjà utilisé sur cette machine"
	case strings.Contains(c, "single_velocity"):
		return "un proxy Velocity existe déjà"
	case strings.Contains(c, "name"):
		return "nom déjà utilisé"
	}
	return c
}

// ---------- Utilisateurs ----------

// User : compte utilisateur.
type User struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	hash      string
}

// PasswordHash renvoie le hash stocké.
func (u *User) PasswordHash() string { return u.hash }

// CountUsers compte les utilisateurs.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

// CreateUser crée un utilisateur.
func (s *Store) CreateUser(ctx context.Context, username, hash, role string) (*User, error) {
	u := &User{Username: username, Role: role, hash: hash}
	err := s.DB.QueryRow(ctx, `INSERT INTO users(username, password_hash, role) VALUES ($1,$2,$3) RETURNING id, created_at`,
		username, hash, role).Scan(&u.ID, &u.CreatedAt)
	return u, mapErr(err)
}

// UserByName cherche un utilisateur par nom.
func (s *Store) UserByName(ctx context.Context, username string) (*User, error) {
	u := &User{}
	err := s.DB.QueryRow(ctx, `SELECT id, username, role, created_at, password_hash FROM users WHERE username=$1`, username).
		Scan(&u.ID, &u.Username, &u.Role, &u.CreatedAt, &u.hash)
	return u, mapErr(err)
}

// UserByID cherche un utilisateur par id.
func (s *Store) UserByID(ctx context.Context, id int64) (*User, error) {
	u := &User{}
	err := s.DB.QueryRow(ctx, `SELECT id, username, role, created_at, password_hash FROM users WHERE id=$1`, id).
		Scan(&u.ID, &u.Username, &u.Role, &u.CreatedAt, &u.hash)
	return u, mapErr(err)
}

// ListUsers liste les utilisateurs.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, username, role, created_at FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (User, error) {
		var u User
		err := r.Scan(&u.ID, &u.Username, &u.Role, &u.CreatedAt)
		return u, err
	})
}

// UpdateUser modifie rôle et/ou mot de passe (champs vides ignorés).
// Refuse de retirer le dernier administrateur.
func (s *Store) UpdateUser(ctx context.Context, id int64, role, hash string) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if role != "" && role != "admin" {
			if err := ensureOtherAdmin(ctx, tx, id); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE users SET
			role = COALESCE(NULLIF($2,''), role),
			password_hash = COALESCE(NULLIF($3,''), password_hash)
			WHERE id=$1`, id, role, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if hash != "" {
			_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, id)
		}
		return err
	})
}

// DeleteUser supprime un utilisateur (sauf le dernier admin).
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := ensureOtherAdmin(ctx, tx, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1`, id)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

func ensureOtherAdmin(ctx context.Context, tx pgx.Tx, id int64) error {
	var others int
	var isAdmin bool
	if err := tx.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE role='admin' AND id<>$1),
		bool_or(role='admin' AND id=$1)
		FROM users`, id).Scan(&others, &isAdmin); err != nil {
		return err
	}
	if isAdmin && others == 0 {
		return fmt.Errorf("%w: impossible de retirer le dernier administrateur", ErrForbidden)
	}
	return nil
}

// ---------- Sessions ----------

// CreateSession enregistre une session.
func (s *Store) CreateSession(ctx context.Context, token string, userID int64, csrf string, ttl time.Duration) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO sessions(token_hash, user_id, csrf, expires_at) VALUES ($1,$2,$3,$4)`,
		HashToken(token), userID, csrf, time.Now().Add(ttl))
	return err
}

// SessionUser résout une session valide ; prolonge l'expiration (fenêtre glissante).
func (s *Store) SessionUser(ctx context.Context, token string, ttl time.Duration) (*User, string, error) {
	u := &User{}
	var csrf string
	err := s.DB.QueryRow(ctx, `UPDATE sessions SET expires_at = $2
		FROM users WHERE sessions.token_hash=$1 AND sessions.expires_at > now() AND users.id = sessions.user_id
		RETURNING users.id, users.username, users.role, users.created_at, sessions.csrf`,
		HashToken(token), time.Now().Add(ttl)).Scan(&u.ID, &u.Username, &u.Role, &u.CreatedAt, &csrf)
	return u, csrf, mapErr(err)
}

// DeleteSession supprime une session.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, HashToken(token))
	return err
}

// PurgeSessions supprime les sessions expirées.
func (s *Store) PurgeSessions(ctx context.Context) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= now()`)
	return err
}

// ---------- Agents ----------

// Agent : machine gérée.
type Agent struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Hostname     string     `json:"hostname"`
	OS           string     `json:"os"`
	Arch         string     `json:"arch"`
	CPUs         int        `json:"cpus"`
	MemTotalMB   int64      `json:"mem_total_mb"`
	AgentVersion string     `json:"agent_version"`
	Runtime      string     `json:"runtime"`
	BindAddr     string     `json:"bind_addr"`
	Enrolled     bool       `json:"enrolled"`
	CertSerial   string     `json:"-"`
	CreatedAt    time.Time  `json:"created_at"`
	LastSeen     *time.Time `json:"last_seen"`
}

const agentCols = `id, name, hostname, os, arch, cpus, mem_total_mb, agent_version, runtime, bind_addr, COALESCE(cert_serial,''), created_at, last_seen`

func scanAgent(r pgx.Row) (Agent, error) {
	var a Agent
	err := r.Scan(&a.ID, &a.Name, &a.Hostname, &a.OS, &a.Arch, &a.CPUs, &a.MemTotalMB, &a.AgentVersion, &a.Runtime, &a.BindAddr, &a.CertSerial, &a.CreatedAt, &a.LastSeen)
	a.Enrolled = a.CertSerial != ""
	return a, err
}

// CreateAgentWithToken crée un agent en attente et son jeton d'enrôlement.
func (s *Store) CreateAgentWithToken(ctx context.Context, id, name, secret string, ttl time.Duration) error {
	return mapErr(pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO agents(id, name) VALUES ($1,$2)`, id, name); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO enroll_tokens(secret_hash, agent_id, expires_at) VALUES ($1,$2,$3)`,
			HashToken(secret), id, time.Now().Add(ttl))
		return err
	}))
}

// NewEnrollToken crée un nouveau jeton pour un agent existant (ré-enrôlement).
func (s *Store) NewEnrollToken(ctx context.Context, agentID, secret string, ttl time.Duration) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO enroll_tokens(secret_hash, agent_id, expires_at) VALUES ($1,$2,$3)`,
		HashToken(secret), agentID, time.Now().Add(ttl))
	return mapErr(err)
}

// ConsumeEnrollToken valide et consomme un jeton ; renvoie l'ID de l'agent.
// sign est appelé dans la transaction pour produire le certificat.
func (s *Store) ConsumeEnrollToken(ctx context.Context, secret string, sign func(agentID string) (serial string, err error)) (string, error) {
	var agentID string
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE enroll_tokens SET used_at=now()
			WHERE secret_hash=$1 AND used_at IS NULL AND expires_at > now()
			RETURNING agent_id`, HashToken(secret)).Scan(&agentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: jeton invalide, expiré ou déjà utilisé", ErrForbidden)
		}
		if err != nil {
			return err
		}
		serial, err := sign(agentID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE agents SET cert_serial=$2, enrolled_at=now() WHERE id=$1`, agentID, serial)
		return err
	})
	return agentID, err
}

// ListAgents liste les agents.
func (s *Store) ListAgents(ctx context.Context) ([]Agent, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+agentCols+` FROM agents ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Agent, error) { return scanAgent(r) })
}

// GetAgent renvoie un agent.
func (s *Store) GetAgent(ctx context.Context, id string) (Agent, error) {
	a, err := scanAgent(s.DB.QueryRow(ctx, `SELECT `+agentCols+` FROM agents WHERE id=$1`, id))
	return a, mapErr(err)
}

// UpdateAgentHello enregistre les infos envoyées par l'agent à la connexion.
func (s *Store) UpdateAgentHello(ctx context.Context, a Agent) error {
	_, err := s.DB.Exec(ctx, `UPDATE agents SET hostname=$2, os=$3, arch=$4, cpus=$5, mem_total_mb=$6,
		agent_version=$7, runtime=$8, bind_addr=$9, last_seen=now() WHERE id=$1`,
		a.ID, a.Hostname, a.OS, a.Arch, a.CPUs, a.MemTotalMB, a.AgentVersion, a.Runtime, a.BindAddr)
	return err
}

// TouchAgent met à jour last_seen.
func (s *Store) TouchAgent(ctx context.Context, id string) error {
	_, err := s.DB.Exec(ctx, `UPDATE agents SET last_seen=now() WHERE id=$1`, id)
	return err
}

// DeleteAgent supprime un agent sans serveur.
func (s *Store) DeleteAgent(ctx context.Context, id string) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM agents WHERE id=$1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23503" {
			return fmt.Errorf("%w: supprimer d'abord les serveurs de cette machine", ErrConflict)
		}
	}
	return err
}

// ---------- Serveurs ----------

// Server : définition d'un serveur Minecraft.
type Server struct {
	ID          string    `json:"id"`
	AgentID     string    `json:"agent_id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	MCVersion   string    `json:"mc_version"`
	MemoryMB    int       `json:"memory_mb"`
	Port        int       `json:"port"`
	JavaImage   string    `json:"java_image"`
	JVMFlags    []string  `json:"jvm_flags"`
	AutoRestart bool      `json:"auto_restart"`
	CreatedAt   time.Time `json:"created_at"`

	AutoRestartMax      int `json:"auto_restart_max"`
	BackupKeep          int `json:"backup_keep"`
	BackupIntervalHours int `json:"backup_interval_hours"`
}

// Spec renvoie la description envoyée à l'agent.
func (v Server) Spec() protocol.ServerSpec {
	return protocol.ServerSpec{
		ID: v.ID, Name: v.Name, Type: v.Type, MCVersion: v.MCVersion, MemoryMB: v.MemoryMB, Port: v.Port,
		JavaImage: v.JavaImage, JVMFlags: v.JVMFlags, AcceptEULA: true,
		AutoRestart: v.AutoRestart, AutoRestartMax: v.AutoRestartMax,
		BackupKeep: v.BackupKeep, BackupIntervalHours: v.BackupIntervalHours,
	}
}

const serverCols = `id, agent_id, name, type, mc_version, memory_mb, port, java_image, jvm_flags, auto_restart, created_at,
	auto_restart_max, backup_keep, backup_interval_hours`

func scanServer(r pgx.Row) (Server, error) {
	var v Server
	err := r.Scan(&v.ID, &v.AgentID, &v.Name, &v.Type, &v.MCVersion, &v.MemoryMB, &v.Port, &v.JavaImage, &v.JVMFlags, &v.AutoRestart, &v.CreatedAt,
		&v.AutoRestartMax, &v.BackupKeep, &v.BackupIntervalHours)
	return v, err
}

// CreateServer insère un serveur.
func (s *Store) CreateServer(ctx context.Context, v Server) (Server, error) {
	if v.JVMFlags == nil {
		v.JVMFlags = []string{}
	}
	if v.AutoRestartMax == 0 {
		v.AutoRestartMax = 3
	}
	out, err := scanServer(s.DB.QueryRow(ctx, `INSERT INTO servers(id, agent_id, name, type, mc_version, memory_mb, port, java_image, jvm_flags, auto_restart,
		auto_restart_max, backup_keep, backup_interval_hours)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING `+serverCols,
		v.ID, v.AgentID, v.Name, v.Type, v.MCVersion, v.MemoryMB, v.Port, v.JavaImage, v.JVMFlags, v.AutoRestart,
		v.AutoRestartMax, v.BackupKeep, v.BackupIntervalHours))
	return out, mapErr(err)
}

// UpdateServerSettings enregistre les paramètres modifiables d'un serveur.
func (s *Store) UpdateServerSettings(ctx context.Context, v Server) (Server, error) {
	if v.JVMFlags == nil {
		v.JVMFlags = []string{}
	}
	out, err := scanServer(s.DB.QueryRow(ctx, `UPDATE servers SET memory_mb=$2, java_image=$3, jvm_flags=$4, auto_restart=$5,
		auto_restart_max=$6, backup_keep=$7, backup_interval_hours=$8 WHERE id=$1 RETURNING `+serverCols,
		v.ID, v.MemoryMB, v.JavaImage, v.JVMFlags, v.AutoRestart, v.AutoRestartMax, v.BackupKeep, v.BackupIntervalHours))
	return out, mapErr(err)
}

// ListServers liste les serveurs.
func (s *Store) ListServers(ctx context.Context) ([]Server, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+serverCols+` FROM servers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Server, error) { return scanServer(r) })
}

// GetServer renvoie un serveur.
func (s *Store) GetServer(ctx context.Context, id string) (Server, error) {
	v, err := scanServer(s.DB.QueryRow(ctx, `SELECT `+serverCols+` FROM servers WHERE id=$1`, id))
	return v, mapErr(err)
}

// DeleteServer supprime un serveur.
func (s *Store) DeleteServer(ctx context.Context, id string) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM servers WHERE id=$1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
