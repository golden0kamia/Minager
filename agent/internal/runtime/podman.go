package runtime

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/golden0kamia/minager/internal/protocol"
)

// apiPrefix : l'API libpod accepte tout préfixe de version >= minimum supporté.
const apiPrefix = "/v4.0.0/libpod"

// Podman pilote Podman via son API REST (socket Unix, `podman system service`
// ou unité systemd podman.socket).
type Podman struct {
	socket    string
	bindAddr  string
	mountOpts []string
	http      *http.Client // requêtes courtes
	stream    *http.Client // flux (logs, pull)
}

// NewPodman crée un client libpod.
func NewPodman(socket, bindAddr string, mountOpts []string) *Podman {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", socket)
	}
	return &Podman{
		socket:    socket,
		bindAddr:  bindAddr,
		mountOpts: mountOpts,
		http:      &http.Client{Transport: &http.Transport{DialContext: dial}, Timeout: 60 * time.Second},
		stream:    &http.Client{Transport: &http.Transport{DialContext: dial}},
	}
}

func (p *Podman) Name() string { return "podman" }

type apiError struct {
	Status int
	Msg    string
}

func (e *apiError) Error() string { return fmt.Sprintf("podman: HTTP %d: %s", e.Status, e.Msg) }

func (p *Podman) do(ctx context.Context, c *http.Client, method, path string, query url.Values, body any) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	u := "http://d" + apiPrefix + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("podman (%s): %w", p.socket, err)
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		var e struct {
			Message string `json:"message"`
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = json.Unmarshal(b, &e)
		if e.Message == "" {
			e.Message = strings.TrimSpace(string(b))
		}
		if resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, e.Message)
		}
		return nil, &apiError{Status: resp.StatusCode, Msg: e.Message}
	}
	return resp, nil
}

func (p *Podman) simple(ctx context.Context, method, path string, query url.Values, body, out any) error {
	resp, err := p.do(ctx, p.http, method, path, query, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func (p *Podman) pull(ctx context.Context, image string) error {
	var exists bool
	if resp, err := p.do(ctx, p.http, http.MethodGet, "/images/"+url.PathEscape(image)+"/exists", nil, nil); err == nil {
		resp.Body.Close()
		exists = true
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	if exists {
		return nil
	}
	resp, err := p.do(ctx, p.stream, http.MethodPost, "/images/pull", url.Values{"reference": {image}, "quiet": {"true"}}, nil)
	if err != nil {
		return fmt.Errorf("pull %s: %w", image, err)
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(resp.Body)
	for {
		var m struct {
			Error string `json:"error"`
		}
		if err := dec.Decode(&m); err == io.EOF {
			return nil
		} else if err != nil {
			return fmt.Errorf("pull %s: %w", image, err)
		}
		if m.Error != "" {
			return fmt.Errorf("pull %s: %s", image, m.Error)
		}
	}
}

// Prepare télécharge l'image et (re)crée le conteneur.
func (p *Podman) Prepare(ctx context.Context, spec protocol.ServerSpec, dir string) error {
	image := spec.JavaImage
	if image == "" {
		image = protocol.JavaImageFor(spec.MCVersion)
	}
	if err := p.pull(ctx, image); err != nil {
		return err
	}
	_ = p.Remove(ctx, spec.ID)

	opts := append([]string{"rbind"}, p.mountOpts...)
	hostIP := p.bindAddr
	body := map[string]any{
		"name":     ContainerName(spec.ID),
		"image":    image,
		"command":  JavaArgs(spec),
		"work_dir": "/data",
		"stdin":    true,
		"terminal": false,
		"labels": map[string]string{
			"minager.server": spec.ID,
			"minager.type":   spec.Type,
		},
		"mounts": []map[string]any{{
			"destination": "/data",
			"type":        "bind",
			"source":      dir,
			"options":     opts,
		}},
		"portmappings": []map[string]any{{
			"host_ip":        hostIP,
			"host_port":      spec.Port,
			"container_port": 25565,
			"protocol":       "tcp",
		}},
		"resource_limits": map[string]any{
			"memory": map[string]any{"limit": MemoryLimitBytes(spec.MemoryMB)},
		},
	}
	return p.simple(ctx, http.MethodPost, "/containers/create", nil, body, nil)
}

func (p *Podman) Start(ctx context.Context, spec protocol.ServerSpec, dir string) error {
	st, err := p.State(ctx, spec.ID)
	if err != nil {
		return err
	}
	if !st.Exists {
		if err := p.Prepare(ctx, spec, dir); err != nil {
			return err
		}
	}
	err = p.simple(ctx, http.MethodPost, "/containers/"+ContainerName(spec.ID)+"/start", nil, nil, nil)
	return err
}

func (p *Podman) Kill(ctx context.Context, id string) error {
	return p.simple(ctx, http.MethodPost, "/containers/"+ContainerName(id)+"/kill", url.Values{"signal": {"SIGKILL"}}, nil, nil)
}

func (p *Podman) Remove(ctx context.Context, id string) error {
	err := p.simple(ctx, http.MethodDelete, "/containers/"+ContainerName(id), url.Values{"force": {"true"}}, nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (p *Podman) State(ctx context.Context, id string) (State, error) {
	var out struct {
		State struct {
			Running  bool `json:"Running"`
			ExitCode int  `json:"ExitCode"`
		} `json:"State"`
	}
	err := p.simple(ctx, http.MethodGet, "/containers/"+ContainerName(id)+"/json", nil, nil, &out)
	if errors.Is(err, ErrNotFound) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	return State{Exists: true, Running: out.State.Running, ExitCode: out.State.ExitCode}, nil
}

func (p *Podman) Stats(ctx context.Context, id string) (Stats, error) {
	var out struct {
		Error any `json:"Error"`
		Stats []struct {
			CPU       float64 `json:"CPU"`
			MemUsage  uint64  `json:"MemUsage"`
			MemLimit  uint64  `json:"MemLimit"`
			NetInput  uint64  `json:"NetInput"`
			NetOutput uint64  `json:"NetOutput"`
		} `json:"Stats"`
	}
	q := url.Values{"containers": {ContainerName(id)}, "stream": {"false"}}
	if err := p.simple(ctx, http.MethodGet, "/containers/stats", q, nil, &out); err != nil {
		return Stats{}, err
	}
	if len(out.Stats) == 0 {
		return Stats{}, ErrNotFound
	}
	s := out.Stats[0]
	return Stats{CPUPercent: s.CPU, MemUsed: s.MemUsage, MemLimit: s.MemLimit, NetRx: s.NetInput, NetTx: s.NetOutput}, nil
}

// SendLine écrit une ligne sur l'entrée standard du conteneur via attach.
func (p *Podman) SendLine(ctx context.Context, id, line string) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", p.socket)
	if err != nil {
		return fmt.Errorf("podman: %w", err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	}
	path := apiPrefix + "/containers/" + ContainerName(id) + "/attach?stream=true&stdin=true&stdout=false&stderr=false"
	req := "POST " + path + " HTTP/1.1\r\nHost: d\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: 0\r\n\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		return err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		return fmt.Errorf("attach: %w", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols && resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("attach: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	if _, err := io.WriteString(conn, line+"\n"); err != nil {
		return fmt.Errorf("attach: %w", err)
	}
	// laisse le temps à podman de relayer avant de fermer
	time.Sleep(150 * time.Millisecond)
	return nil
}

// Follow lit les logs (flux multiplexé stdout/stderr, en-têtes de 8 octets).
func (p *Podman) Follow(ctx context.Context, id string, opts FollowOpts, fn func(string)) error {
	q := url.Values{"follow": {"true"}, "stdout": {"true"}, "stderr": {"true"}}
	if !opts.Since.IsZero() {
		q.Set("since", strconv.FormatInt(opts.Since.Unix(), 10))
	} else {
		q.Set("tail", strconv.Itoa(opts.Tail))
	}
	resp, err := p.do(ctx, p.stream, http.MethodGet, "/containers/"+ContainerName(id)+"/logs", q, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return demuxLines(resp.Body, fn)
}

// demuxLines décode le format multiplexé docker/podman et découpe en lignes.
func demuxLines(r io.Reader, fn func(string)) error {
	br := bufio.NewReaderSize(r, 64<<10)
	var partial [3][]byte
	hdr := make([]byte, 8)
	for {
		if _, err := io.ReadFull(br, hdr); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return nil
			}
			return err
		}
		stream := hdr[0]
		if stream > 2 {
			stream = 1
		}
		size := binary.BigEndian.Uint32(hdr[4:])
		buf := make([]byte, size)
		if _, err := io.ReadFull(br, buf); err != nil {
			return nil
		}
		data := append(partial[stream], buf...)
		for {
			i := bytes.IndexByte(data, '\n')
			if i < 0 {
				break
			}
			fn(strings.TrimRight(string(data[:i]), "\r"))
			data = data[i+1:]
		}
		partial[stream] = append([]byte(nil), data...)
	}
}
