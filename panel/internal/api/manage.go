package api

// Onglets de la page serveur : paramètres, server.properties, fichiers,
// joueurs et sauvegardes. Les données vivent sur la machine de l'agent ; le
// panel relaie (et découpe en blocs les transferts de fichiers).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/golden0kamia/minager/internal/protocol"
	"github.com/golden0kamia/minager/panel/internal/hub"
	"github.com/golden0kamia/minager/panel/internal/store"
)

const (
	maxUpload     = 2 << 30 // 2 Gio par envoi
	maxEditorSize = 2 << 20 // 2 Mio dans l'éditeur
	agentTimeout  = 30 * time.Second
)

// routesManage enregistre les routes des onglets (rôles selon docs/SPEC.md §2).
func (a *API) routesManage(mux *http.ServeMux, viewer, mod, admin func(http.HandlerFunc) http.Handler) {
	mux.Handle("PATCH /api/servers/{id}", admin(a.updateServer))
	mux.Handle("GET /api/servers/{id}/properties", admin(a.getProperties))
	mux.Handle("PUT /api/servers/{id}/properties", admin(a.setProperties))

	mux.Handle("GET /api/servers/{id}/files", admin(a.listFiles))
	mux.Handle("DELETE /api/servers/{id}/files", admin(a.deleteFile))
	mux.Handle("GET /api/servers/{id}/files/content", admin(a.getFileContent))
	mux.Handle("PUT /api/servers/{id}/files/content", admin(a.putFileContent))
	mux.Handle("GET /api/servers/{id}/files/download", admin(a.downloadFile))
	mux.Handle("POST /api/servers/{id}/files/upload", admin(a.uploadFile))
	mux.Handle("POST /api/servers/{id}/files/mkdir", admin(a.mkdir))
	mux.Handle("POST /api/servers/{id}/files/rename", admin(a.renameFile))

	mux.Handle("GET /api/servers/{id}/players", viewer(a.getPlayers))
	mux.Handle("POST /api/servers/{id}/players", mod(a.playerAction))

	mux.Handle("GET /api/servers/{id}/backups", viewer(a.listBackups))
	mux.Handle("POST /api/servers/{id}/backups", mod(a.createBackup))
	mux.Handle("POST /api/servers/{id}/backups/{name}/restore", admin(a.restoreBackup))
	mux.Handle("DELETE /api/servers/{id}/backups/{name}", admin(a.deleteBackup))
	mux.Handle("GET /api/servers/{id}/backups/{name}/download", admin(a.downloadBackup))
}

// call relaie une requête à l'agent du serveur ; les refus de l'agent
// deviennent des erreurs 4xx avec son message.
func (a *API) call(r *http.Request, id, method string, params, result any) error {
	if _, err := a.Store.GetServer(r.Context(), id); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), agentTimeout)
	defer cancel()
	return agentErr(a.Hub.CallServer(ctx, id, method, params, result))
}

func agentErr(err error) error {
	if err == nil || errors.Is(err, hub.ErrAgentOffline) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled) || errors.Is(err, store.ErrNotFound) {
		return err
	}
	if errors.Is(err, protocol.ErrClosed) {
		return hub.ErrAgentOffline
	}
	msg := err.Error()
	if strings.Contains(msg, "introuvable") {
		return &httpErr{http.StatusNotFound, msg}
	}
	if strings.Contains(msg, "méthode inconnue") {
		return &httpErr{http.StatusNotImplemented, "agent trop ancien : mettre à jour minager-agent sur cette machine"}
	}
	return &httpErr{http.StatusConflict, msg}
}

func (a *API) audit(r *http.Request, what string, args ...any) {
	a.Log.Info(what, append(args, "server", r.PathValue("id"), "by", userFrom(r.Context()).Username)...)
}

// ---------- Paramètres ----------

func validJVMFlags(flags []string) error {
	for _, f := range flags {
		if !reFlag.MatchString(f) || strings.HasPrefix(f, "-Xm") || strings.HasPrefix(f, "-jar") {
			return badRequest("option JVM refusée : %q", f)
		}
	}
	return nil
}

func (a *API) updateServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	srv, err := a.Store.GetServer(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var in struct {
		MemoryMB            int      `json:"memory_mb"`
		JavaImage           string   `json:"java_image"`
		JVMFlags            []string `json:"jvm_flags"`
		AutoRestart         bool     `json:"auto_restart"`
		AutoRestartMax      int      `json:"auto_restart_max"`
		BackupKeep          int      `json:"backup_keep"`
		BackupIntervalHours int      `json:"backup_interval_hours"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	in.JavaImage = strings.TrimSpace(in.JavaImage)
	switch {
	case in.MemoryMB < 512 || in.MemoryMB > 262144:
		err = badRequest("mémoire entre 512 et 262144 Mo")
	case in.JavaImage != "" && !reImage.MatchString(in.JavaImage):
		err = badRequest("image Java invalide")
	case in.AutoRestartMax < 1 || in.AutoRestartMax > 20:
		err = badRequest("tentatives de redémarrage entre 1 et 20")
	case in.BackupKeep < 0 || in.BackupKeep > 1000:
		err = badRequest("rétention entre 0 et 1000 sauvegardes")
	case in.BackupIntervalHours < 0 || in.BackupIntervalHours > 720:
		err = badRequest("intervalle de sauvegarde entre 0 et 720 h")
	default:
		err = validJVMFlags(in.JVMFlags)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	srv.MemoryMB, srv.JavaImage, srv.JVMFlags = in.MemoryMB, in.JavaImage, in.JVMFlags
	srv.AutoRestart, srv.AutoRestartMax = in.AutoRestart, in.AutoRestartMax
	srv.BackupKeep, srv.BackupIntervalHours = in.BackupKeep, in.BackupIntervalHours
	// l'agent d'abord : sa copie de la spec doit rester identique à la base
	if err := a.call(r, id, protocol.MethodServerUpdate, srv.Spec(), nil); err != nil {
		a.fail(w, r, err)
		return
	}
	out, err := a.Store.UpdateServerSettings(r.Context(), srv)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	ag, err := a.Store.GetAgent(r.Context(), out.AgentID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "paramètres modifiés")
	writeJSON(w, http.StatusOK, serverView{Server: out, AgentName: ag.Name, Live: a.Hub.LiveOf(id)})
}

func (a *API) getProperties(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p protocol.Properties
	if err := a.call(r, id, protocol.MethodPropertiesGet, protocol.ServerRef{ID: id}, &p); err != nil {
		a.fail(w, r, err)
		return
	}
	if p.Keys == nil {
		p.Keys = []string{}
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *API) setProperties(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Values map[string]string `json:"values"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	if len(in.Values) == 0 || len(in.Values) > 300 {
		a.fail(w, r, badRequest("aucune valeur à enregistrer"))
		return
	}
	if err := a.call(r, id, protocol.MethodPropertiesSet, protocol.Properties{ID: id, Values: in.Values}, nil); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "server.properties modifié", "keys", len(in.Values))
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Fichiers ----------

func (a *API) listFiles(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var l protocol.FileList
	if err := a.call(r, id, protocol.MethodFilesList, protocol.FilePath{ID: id, Path: r.URL.Query().Get("path")}, &l); err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (a *API) deleteFile(w http.ResponseWriter, r *http.Request) {
	id, p := r.PathValue("id"), r.URL.Query().Get("path")
	if err := a.call(r, id, protocol.MethodFilesDelete, protocol.FilePath{ID: id, Path: p}, nil); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "fichier supprimé", "path", p)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) mkdir(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Path string `json:"path"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.call(r, id, protocol.MethodFilesMkdir, protocol.FilePath{ID: id, Path: in.Path}, nil); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) renameFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.call(r, id, protocol.MethodFilesRename, protocol.FileRenameParams{ID: id, From: in.From, To: in.To}, nil); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "fichier renommé", "from", in.From, "to", in.To)
	w.WriteHeader(http.StatusNoContent)
}

// readAll lit un fichier entier (bornée à limit octets).
func (a *API) readAll(r *http.Request, id, p string, limit int64) ([]byte, error) {
	var buf []byte
	for off := int64(0); ; {
		var c protocol.FileChunk
		if err := a.call(r, id, protocol.MethodFilesRead, protocol.FileReadParams{ID: id, Path: p, Offset: off}, &c); err != nil {
			return nil, err
		}
		if c.Size > limit {
			return nil, &httpErr{http.StatusRequestEntityTooLarge, fmt.Sprintf("fichier trop gros pour l'éditeur (%d Mio max) : le télécharger", limit>>20)}
		}
		buf = append(buf, c.Data...)
		off += int64(len(c.Data))
		if c.EOF || len(c.Data) == 0 {
			return buf, nil
		}
	}
}

func (a *API) getFileContent(w http.ResponseWriter, r *http.Request) {
	id, p := r.PathValue("id"), r.URL.Query().Get("path")
	b, err := a.readAll(r, id, p, maxEditorSize)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		a.fail(w, r, &httpErr{http.StatusUnsupportedMediaType, "fichier binaire : le télécharger"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": p, "content": string(b), "size": len(b)})
}

func (a *API) putFileContent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 2*maxEditorSize))
	if err := dec.Decode(&in); err != nil {
		a.fail(w, r, badRequest("JSON invalide: %v", err))
		return
	}
	if len(in.Content) > maxEditorSize {
		a.fail(w, r, &httpErr{http.StatusRequestEntityTooLarge, "contenu trop gros pour l'éditeur"})
		return
	}
	if err := a.sendFile(r, id, in.Path, strings.NewReader(in.Content)); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "fichier modifié", "path", in.Path)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) uploadFile(w http.ResponseWriter, r *http.Request) {
	id, p := r.PathValue("id"), r.URL.Query().Get("path")
	if err := a.sendFile(r, id, p, http.MaxBytesReader(w, r.Body, maxUpload)); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			err = &httpErr{http.StatusRequestEntityTooLarge, fmt.Sprintf("fichier trop gros (%d Gio max)", maxUpload>>30)}
		}
		a.fail(w, r, err)
		return
	}
	a.audit(r, "fichier envoyé", "path", p)
	w.WriteHeader(http.StatusNoContent)
}

// sendFile transmet src à l'agent par blocs ; le fichier n'apparaît qu'une
// fois complet (renommage atomique côté agent).
func (a *API) sendFile(r *http.Request, id, p string, src io.Reader) error {
	if strings.TrimSpace(p) == "" {
		return badRequest("chemin requis")
	}
	upload := newID()
	buf := make([]byte, protocol.ChunkSize)
	var off int64
	for {
		n, err := io.ReadFull(src, buf)
		done := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
		if err != nil && !done {
			return err
		}
		wp := protocol.FileWriteParams{ID: id, Path: p, Upload: upload, Offset: off, Data: buf[:n], Done: done}
		if err := a.call(r, id, protocol.MethodFilesWrite, wp, nil); err != nil {
			return err
		}
		off += int64(n)
		if done {
			return nil
		}
	}
}

func (a *API) downloadFile(w http.ResponseWriter, r *http.Request) {
	id, p := r.PathValue("id"), r.URL.Query().Get("path")
	a.stream(w, r, path.Base(p), func(off int64) (protocol.FileChunk, error) {
		var c protocol.FileChunk
		err := a.call(r, id, protocol.MethodFilesRead, protocol.FileReadParams{ID: id, Path: p, Offset: off}, &c)
		return c, err
	})
}

// stream envoie un fichier lu par blocs ; la taille annoncée est celle du
// premier bloc (un fichier qui grossit pendant le transfert est tronqué).
func (a *API) stream(w http.ResponseWriter, r *http.Request, name string, read func(off int64) (protocol.FileChunk, error)) {
	c, err := read(0)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	size := c.Size
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	h.Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	var off int64
	for {
		data := c.Data
		if off+int64(len(data)) > size {
			data = data[:size-off]
		}
		if _, err := w.Write(data); err != nil {
			return
		}
		off += int64(len(data))
		if c.EOF || off >= size || len(c.Data) == 0 {
			return
		}
		if c, err = read(off); err != nil {
			a.Log.Warn("téléchargement interrompu", "file", name, "err", err)
			return
		}
	}
}

// ---------- Joueurs ----------

func (a *API) getPlayers(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p protocol.PlayersInfo
	if err := a.call(r, id, protocol.MethodPlayersGet, protocol.ServerRef{ID: id}, &p); err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *API) playerAction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Action string `json:"action"`
		Target string `json:"target"`
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	act := protocol.PlayerAction{ID: id, Action: in.Action, Target: in.Target, Reason: in.Reason}
	if err := a.call(r, id, protocol.MethodPlayersAction, act, nil); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "action joueur", "action", in.Action, "target", in.Target)
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Sauvegardes ----------

func (a *API) listBackups(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var l protocol.BackupList
	if err := a.call(r, id, protocol.MethodBackupList, protocol.ServerRef{ID: id}, &l); err != nil {
		a.fail(w, r, err)
		return
	}
	if l.Backups == nil {
		l.Backups = []protocol.BackupInfo{}
	}
	writeJSON(w, http.StatusOK, l)
}

func (a *API) createBackup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := a.call(r, id, protocol.MethodBackupCreate, protocol.ServerRef{ID: id}, nil); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "sauvegarde lancée")
	w.WriteHeader(http.StatusAccepted)
}

func (a *API) restoreBackup(w http.ResponseWriter, r *http.Request) {
	id, name := r.PathValue("id"), r.PathValue("name")
	if err := a.call(r, id, protocol.MethodBackupRestore, protocol.BackupRef{ID: id, Name: name}, nil); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "restauration lancée", "backup", name)
	w.WriteHeader(http.StatusAccepted)
}

func (a *API) deleteBackup(w http.ResponseWriter, r *http.Request) {
	id, name := r.PathValue("id"), r.PathValue("name")
	if err := a.call(r, id, protocol.MethodBackupDelete, protocol.BackupRef{ID: id, Name: name}, nil); err != nil {
		a.fail(w, r, err)
		return
	}
	a.audit(r, "sauvegarde supprimée", "backup", name)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) downloadBackup(w http.ResponseWriter, r *http.Request) {
	id, name := r.PathValue("id"), r.PathValue("name")
	srv, err := a.Store.GetServer(r.Context(), id)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.stream(w, r, srv.Name+"-"+name, func(off int64) (protocol.FileChunk, error) {
		var c protocol.FileChunk
		err := a.call(r, id, protocol.MethodBackupRead, protocol.BackupReadParams{ID: id, Name: name, Offset: off}, &c)
		return c, err
	})
}
