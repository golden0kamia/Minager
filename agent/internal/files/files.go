// Package files donne un accès confiné au dossier d'un serveur (explorateur,
// éditeur, envoi et téléchargement). Toutes les opérations passent par
// os.Root : un chemin ou un lien symbolique ne peut pas sortir du dossier.
package files

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/golden0kamia/minager/internal/protocol"
)

// Hidden : noms internes à l'agent, invisibles et intouchables (FIFO console).
var Hidden = map[string]bool{".minager-console": true}

const uploadMarker = ".minager-upload-"

var reUpload = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// Clean normalise un chemin relatif (« / », « \ » et « .. » neutralisés) ;
// renvoie « . » pour la racine.
func Clean(p string) (string, error) {
	p = strings.ReplaceAll(p, "\\", "/")
	if strings.ContainsRune(p, 0) {
		return "", errors.New("chemin invalide")
	}
	rel := strings.TrimPrefix(path.Clean("/"+p), "/")
	if rel == "" {
		return ".", nil
	}
	for _, part := range strings.Split(rel, "/") {
		if Hidden[part] || strings.Contains(part, uploadMarker) {
			return "", fmt.Errorf("chemin réservé : %s", part)
		}
	}
	return rel, nil
}

func open(dir string) (*os.Root, error) {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("dossier du serveur : %w", err)
	}
	return r, nil
}

// List renvoie le contenu d'un répertoire (dossiers d'abord, puis par nom).
func List(dir, p string) (protocol.FileList, error) {
	rel, err := Clean(p)
	if err != nil {
		return protocol.FileList{}, err
	}
	r, err := open(dir)
	if err != nil {
		return protocol.FileList{}, err
	}
	defer r.Close()
	f, err := r.Open(rel)
	if err != nil {
		return protocol.FileList{}, notFound(err)
	}
	defer f.Close()
	ents, err := f.ReadDir(-1)
	if err != nil {
		return protocol.FileList{}, fmt.Errorf("%s n'est pas un dossier", rel)
	}
	out := protocol.FileList{Path: rel, Entries: make([]protocol.FileEntry, 0, len(ents))}
	for _, e := range ents {
		if Hidden[e.Name()] || strings.Contains(e.Name(), uploadMarker) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		mode := info.Mode()
		if !mode.IsDir() && !mode.IsRegular() && mode&fs.ModeSymlink == 0 {
			continue // FIFO, socket, périphérique
		}
		fe := protocol.FileEntry{Name: e.Name(), Dir: mode.IsDir(), ModTime: info.ModTime()}
		if mode&fs.ModeSymlink != 0 {
			// cible confinée : suivie seulement si elle reste dans le dossier
			if st, err := r.Stat(path.Join(rel, e.Name())); err == nil {
				fe.Dir = st.IsDir()
				info = st
			}
		}
		if !fe.Dir {
			fe.Size = info.Size()
		}
		out.Entries = append(out.Entries, fe)
	}
	sort.Slice(out.Entries, func(i, j int) bool {
		a, b := out.Entries[i], out.Entries[j]
		if a.Dir != b.Dir {
			return a.Dir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out, nil
}

// Read lit un bloc d'au plus protocol.ChunkSize octets.
func Read(dir, p string, offset int64, limit int) (protocol.FileChunk, error) {
	rel, err := Clean(p)
	if err != nil {
		return protocol.FileChunk{}, err
	}
	r, err := open(dir)
	if err != nil {
		return protocol.FileChunk{}, err
	}
	defer r.Close()
	return ReadRoot(r, rel, offset, limit)
}

// ReadRoot lit un bloc d'un fichier régulier sous r.
func ReadRoot(r *os.Root, rel string, offset int64, limit int) (protocol.FileChunk, error) {
	if limit <= 0 || limit > protocol.ChunkSize {
		limit = protocol.ChunkSize
	}
	if offset < 0 {
		return protocol.FileChunk{}, errors.New("position invalide")
	}
	st, err := r.Stat(rel)
	if err != nil {
		return protocol.FileChunk{}, notFound(err)
	}
	if !st.Mode().IsRegular() {
		return protocol.FileChunk{}, fmt.Errorf("%s n'est pas un fichier", rel)
	}
	f, err := r.Open(rel)
	if err != nil {
		return protocol.FileChunk{}, notFound(err)
	}
	defer f.Close()
	buf := make([]byte, limit)
	n, err := f.ReadAt(buf, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return protocol.FileChunk{}, err
	}
	return protocol.FileChunk{Data: buf[:n], Size: st.Size(), EOF: offset+int64(n) >= st.Size()}, nil
}

// Write écrit un bloc dans le fichier temporaire de l'envoi ; Done le met en place.
func Write(dir string, w protocol.FileWriteParams) error {
	rel, err := Clean(w.Path)
	if err != nil {
		return err
	}
	if rel == "." {
		return errors.New("chemin de fichier requis")
	}
	if !reUpload.MatchString(w.Upload) {
		return errors.New("identifiant d'envoi invalide")
	}
	if len(w.Data) > protocol.ChunkSize {
		return errors.New("bloc trop gros")
	}
	r, err := open(dir)
	if err != nil {
		return err
	}
	defer r.Close()
	if st, err := r.Stat(rel); err == nil && st.IsDir() {
		return fmt.Errorf("%s est un dossier", rel)
	}
	if parent := path.Dir(rel); parent != "." {
		if st, err := r.Stat(parent); err != nil || !st.IsDir() {
			return fmt.Errorf("dossier %s introuvable", parent)
		}
	}
	tmp := path.Join(path.Dir(rel), "."+path.Base(rel)+uploadMarker+w.Upload)
	flags := os.O_WRONLY
	if w.Offset == 0 {
		flags |= os.O_CREATE | os.O_TRUNC
	}
	f, err := r.OpenFile(tmp, flags, 0o644)
	if err != nil {
		return fmt.Errorf("envoi %s : %w", rel, err)
	}
	st, err := f.Stat()
	if err == nil && st.Size() != w.Offset {
		err = fmt.Errorf("bloc hors séquence (attendu %d, reçu %d)", st.Size(), w.Offset)
	}
	if err == nil && len(w.Data) > 0 {
		_, err = f.WriteAt(w.Data, w.Offset)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = r.Remove(tmp)
		return err
	}
	if w.Done {
		if err := r.Rename(tmp, rel); err != nil {
			_ = r.Remove(tmp)
			return err
		}
	}
	return nil
}

// Mkdir crée un dossier (et ses parents).
func Mkdir(dir, p string) error {
	rel, err := Clean(p)
	if err != nil {
		return err
	}
	if rel == "." {
		return errors.New("nom de dossier requis")
	}
	r, err := open(dir)
	if err != nil {
		return err
	}
	defer r.Close()
	return r.MkdirAll(rel, 0o755)
}

// Delete supprime un fichier ou un dossier (récursivement).
func Delete(dir, p string) error {
	rel, err := Clean(p)
	if err != nil {
		return err
	}
	if rel == "." {
		return errors.New("impossible de supprimer la racine du serveur")
	}
	r, err := open(dir)
	if err != nil {
		return err
	}
	defer r.Close()
	if _, err := r.Lstat(rel); err != nil {
		return notFound(err)
	}
	return r.RemoveAll(rel)
}

// Rename renomme ou déplace ; refuse d'écraser une destination existante.
func Rename(dir, from, to string) error {
	src, err := Clean(from)
	if err != nil {
		return err
	}
	dst, err := Clean(to)
	if err != nil {
		return err
	}
	if src == "." || dst == "." {
		return errors.New("chemin requis")
	}
	if dst == src || strings.HasPrefix(dst, src+"/") {
		return errors.New("destination invalide")
	}
	r, err := open(dir)
	if err != nil {
		return err
	}
	defer r.Close()
	if _, err := r.Lstat(src); err != nil {
		return notFound(err)
	}
	if _, err := r.Lstat(dst); err == nil {
		return fmt.Errorf("%s existe déjà", dst)
	}
	return r.Rename(src, dst)
}

func notFound(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("fichier introuvable")
	}
	return err
}
