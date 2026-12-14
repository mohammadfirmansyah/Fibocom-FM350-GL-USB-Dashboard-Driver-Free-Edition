package setup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
)

// Progress is written by the elevated installer and polled by the GUI.
type Progress struct {
	Action  string    `json:"action"` // install | uninstall
	Step    string    `json:"step"`
	Percent int       `json:"percent"`
	Message string    `json:"message"`
	Done    bool      `json:"done"`
	OK      bool      `json:"ok"`
	Error   string    `json:"error,omitempty"`
	Warns   []string  `json:"warnings,omitempty"`
	Log     []string  `json:"log"`
	Version string    `json:"version"`
	Port    int       `json:"port,omitempty"`
	Updated time.Time `json:"updated"`
}

type reporter struct {
	mu   sync.Mutex
	path string
	p    Progress
	echo func(string) // console output (quiet/CLI)
}

func newReporter(path, action string, echo func(string)) *reporter {
	r := &reporter{path: path, echo: echo, p: Progress{Action: action, Version: appinfo.Version, Log: []string{}}}
	r.save()
	return r
}

func (r *reporter) step(step string, pct int, msg string) {
	r.mu.Lock()
	r.p.Step, r.p.Percent, r.p.Message = step, pct, msg
	r.p.Log = append(r.p.Log, time.Now().Format("15:04:05")+"  "+msg)
	r.mu.Unlock()
	logx.Infof("setup", "[%d%%] %s", pct, msg)
	if r.echo != nil {
		r.echo(msg)
	}
	r.save()
}

func (r *reporter) warn(msg string) {
	r.mu.Lock()
	r.p.Warns = append(r.p.Warns, msg)
	r.p.Log = append(r.p.Log, time.Now().Format("15:04:05")+"  ⚠ "+msg)
	r.mu.Unlock()
	logx.Warnf("setup", "%s", msg)
	if r.echo != nil {
		r.echo(i18n.S("Warning: ", "Peringatan: ") + msg)
	}
	r.save()
}

func (r *reporter) finish(err error, okMsg string) {
	r.mu.Lock()
	r.p.Done = true
	r.p.OK = err == nil
	if err != nil {
		r.p.Error = err.Error()
		r.p.Message = i18n.S("Failed: ", "Gagal: ") + err.Error()
	} else {
		r.p.Percent = 100
		r.p.Message = okMsg
	}
	r.p.Log = append(r.p.Log, time.Now().Format("15:04:05")+"  "+r.p.Message)
	r.mu.Unlock()
	if err != nil {
		logx.Errorf("setup", "%v", err)
	} else {
		logx.Infof("setup", "%s", okMsg)
	}
	r.save()
}

func (r *reporter) setPort(p int) {
	r.mu.Lock()
	r.p.Port = p
	r.mu.Unlock()
	r.save()
}

func (r *reporter) save() {
	if r.path == "" {
		return
	}
	r.mu.Lock()
	r.p.Updated = time.Now()
	b, _ := json.Marshal(r.p)
	r.mu.Unlock()
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		_ = os.Rename(tmp, r.path)
	}
}

// ReadProgress loads a progress file written by the installer.
func ReadProgress(path string) (Progress, error) {
	var p Progress
	b, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(b, &p)
	return p, err
}

// NewProgressPath returns a fresh progress file path in the user's temp dir.
func NewProgressPath() string {
	return filepath.Join(os.TempDir(), "fm350-setup-"+time.Now().Format("20060102-150405")+".json")
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
