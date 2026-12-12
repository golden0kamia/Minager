package runtime

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/golden0kamia/minager/internal/protocol"
)

// Process exécute les serveurs comme processus locaux (java du PATH).
// Réservé au développement : pas d'isolation, pas de limite mémoire, et les
// serveurs s'arrêtent avec l'agent.
type Process struct {
	mu    sync.Mutex
	procs map[string]*proc
}

type proc struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	done     chan struct{}
	exitCode int

	mu      sync.Mutex
	history []string
	subs    map[int]func(string)
	nextSub int

	lastCPU  uint64
	lastTime time.Time
}

// NewProcess crée le runtime processus.
func NewProcess() *Process { return &Process{procs: make(map[string]*proc)} }

func (p *Process) Name() string { return "process" }

func (p *Process) Prepare(ctx context.Context, spec protocol.ServerSpec, dir string) error {
	if _, err := exec.LookPath("java"); err != nil {
		return errors.New("java introuvable dans le PATH")
	}
	return nil
}

func (p *Process) get(id string) *proc {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.procs[id]
}

func (p *Process) Start(ctx context.Context, spec protocol.ServerSpec, dir string) error {
	if pr := p.get(spec.ID); pr != nil {
		select {
		case <-pr.done:
		default:
			return errors.New("déjà démarré")
		}
	}
	args := JavaArgs(spec)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		return err
	}
	ps := &proc{cmd: cmd, stdin: stdin, done: make(chan struct{}), subs: map[int]func(string){}}
	p.mu.Lock()
	p.procs[spec.ID] = ps
	p.mu.Unlock()

	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			ps.emit(sc.Text())
		}
	}()
	go func() {
		err := cmd.Wait()
		_ = pw.Close()
		ps.exitCode = 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			ps.exitCode = ee.ExitCode()
			// tué par un signal : code 128+n, comme le shell et podman (SIGKILL = 137)
			if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
				ps.exitCode = 128 + int(ws.Signal())
			}
		}
		close(ps.done)
	}()
	return nil
}

func (ps *proc) emit(line string) {
	ps.mu.Lock()
	ps.history = append(ps.history, line)
	if len(ps.history) > 1000 {
		ps.history = ps.history[len(ps.history)-1000:]
	}
	subs := make([]func(string), 0, len(ps.subs))
	for _, f := range ps.subs {
		subs = append(subs, f)
	}
	ps.mu.Unlock()
	for _, f := range subs {
		f(line)
	}
}

func (p *Process) SendLine(ctx context.Context, id, _, line string) error {
	ps := p.get(id)
	if ps == nil {
		return ErrNotFound
	}
	_, err := io.WriteString(ps.stdin, line+"\n")
	return err
}

func (p *Process) Kill(ctx context.Context, id string) error {
	ps := p.get(id)
	if ps == nil || ps.cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-ps.cmd.Process.Pid, syscall.SIGKILL)
}

func (p *Process) Remove(ctx context.Context, id string) error {
	_ = p.Kill(ctx, id)
	p.mu.Lock()
	delete(p.procs, id)
	p.mu.Unlock()
	return nil
}

func (p *Process) State(ctx context.Context, id string) (State, error) {
	ps := p.get(id)
	if ps == nil {
		return State{Exists: true}, nil // « conteneur » toujours considéré comme créé
	}
	select {
	case <-ps.done:
		return State{Exists: true, ExitCode: ps.exitCode}, nil
	default:
		return State{Exists: true, Running: true}, nil
	}
}

// Stats lit /proc/<pid> (CPU du processus principal, RSS).
func (p *Process) Stats(ctx context.Context, id string) (Stats, error) {
	ps := p.get(id)
	if ps == nil || ps.cmd.Process == nil {
		return Stats{}, ErrNotFound
	}
	pid := strconv.Itoa(ps.cmd.Process.Pid)
	var st Stats
	if b, err := os.ReadFile("/proc/" + pid + "/stat"); err == nil {
		s := string(b)
		if i := strings.LastIndexByte(s, ')'); i > 0 {
			f := strings.Fields(s[i+2:])
			if len(f) > 21 {
				ut, _ := strconv.ParseUint(f[11], 10, 64)
				stt, _ := strconv.ParseUint(f[12], 10, 64)
				rss, _ := strconv.ParseUint(f[21], 10, 64)
				st.MemUsed = rss * uint64(os.Getpagesize())
				total := ut + stt
				now := time.Now()
				ps.mu.Lock()
				if !ps.lastTime.IsZero() {
					dt := now.Sub(ps.lastTime).Seconds()
					if dt > 0 {
						st.CPUPercent = float64(total-ps.lastCPU) / 100 / dt * 100 // USER_HZ = 100
					}
				}
				ps.lastCPU, ps.lastTime = total, now
				ps.mu.Unlock()
			}
		}
	}
	return st, nil
}

func (p *Process) Follow(ctx context.Context, id string, opts FollowOpts, fn func(string)) error {
	ps := p.get(id)
	if ps == nil {
		return ErrNotFound
	}
	ps.mu.Lock()
	h := ps.history // l'historique ne couvre que l'exécution courante
	if opts.Since.IsZero() && len(h) > opts.Tail {
		h = h[len(h)-opts.Tail:]
	}
	for _, l := range h {
		fn(l)
	}
	sid := ps.nextSub
	ps.nextSub++
	ps.subs[sid] = fn
	ps.mu.Unlock()
	defer func() {
		ps.mu.Lock()
		delete(ps.subs, sid)
		ps.mu.Unlock()
	}()
	select {
	case <-ctx.Done():
	case <-ps.done:
		time.Sleep(200 * time.Millisecond) // laisse passer les dernières lignes
	}
	return nil
}
