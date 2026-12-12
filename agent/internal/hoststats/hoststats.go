// Package hoststats lit les ressources de la machine (Linux, /proc).
package hoststats

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/golden0kamia/minager/internal/protocol"
)

// Collector calcule le CPU % entre deux appels.
type Collector struct {
	mu              sync.Mutex
	lastIdle, lastT uint64
	diskPath        string
}

// New crée un collecteur ; diskPath = système de fichiers à mesurer.
func New(diskPath string) *Collector { return &Collector{diskPath: diskPath} }

// MemTotalMB renvoie la mémoire totale.
func MemTotalMB() int64 {
	total, _ := meminfo()
	return int64(total / 1024)
}

// Collect renvoie les métriques actuelles.
func (c *Collector) Collect() protocol.HostStats {
	var s protocol.HostStats
	idle, total := cpuTimes()
	c.mu.Lock()
	if c.lastT > 0 && total > c.lastT {
		s.CPUPercent = 100 * (1 - float64(idle-c.lastIdle)/float64(total-c.lastT))
	}
	c.lastIdle, c.lastT = idle, total
	c.mu.Unlock()

	memTotal, memAvail := meminfo()
	s.MemTotalMB = float64(memTotal) / 1024
	s.MemUsedMB = float64(memTotal-memAvail) / 1024

	var fs syscall.Statfs_t
	if syscall.Statfs(c.diskPath, &fs) == nil {
		bs := uint64(fs.Bsize)
		s.DiskTotalGB = float64(fs.Blocks*bs) / 1e9
		s.DiskUsedGB = float64((fs.Blocks-fs.Bfree)*bs) / 1e9
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			s.Load1, _ = strconv.ParseFloat(f[0], 64)
		}
	}
	return s
}

func cpuTimes() (idle, total uint64) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0, 0
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0
	}
	for i, v := range fields[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i == 3 || i == 4 { // idle + iowait
			idle += n
		}
	}
	return idle, total
}

// meminfo renvoie MemTotal et MemAvailable en Kio.
func meminfo() (total, avail uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 {
			continue
		}
		n, _ := strconv.ParseUint(f[1], 10, 64)
		switch f[0] {
		case "MemTotal:":
			total = n
		case "MemAvailable:":
			avail = n
		}
	}
	return total, avail
}
