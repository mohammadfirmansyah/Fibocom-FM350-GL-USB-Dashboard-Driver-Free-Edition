// Package logx is a small leveled logger writing to a size-rotated file, an
// optional console, and an in-memory ring buffer exposed to the dashboard.
package logx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// Level of a log entry.
type Level int

const (
	Debug Level = iota
	Info
	Warn
	Error
)

func (l Level) String() string {
	switch l {
	case Debug:
		return "DEBUG"
	case Info:
		return "INFO"
	case Warn:
		return "WARN"
	default:
		return "ERROR"
	}
}

// Entry is one log line.
type Entry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Source  string    `json:"source"`
	Message string    `json:"message"`
}

type logger struct {
	mu       sync.Mutex
	file     *os.File
	path     string
	size     int64
	maxSize  int64
	keep     int
	console  io.Writer
	minLevel Level
	ring     []Entry
	ringPos  int
	ringFull bool
}

var std = &logger{maxSize: 5 << 20, keep: 3, minLevel: Info, ring: make([]Entry, 3000)}

// Init opens (or creates) the log file at path.
func Init(path string, console bool) error {
	std.mu.Lock()
	defer std.mu.Unlock()
	if console {
		std.console = os.Stdout
	}
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	st, _ := f.Stat()
	std.file, std.path = f, path
	if st != nil {
		std.size = st.Size()
	}
	return nil
}

// Close flushes and closes the log file.
func Close() {
	std.mu.Lock()
	defer std.mu.Unlock()
	if std.file != nil {
		std.file.Close()
		std.file = nil
	}
}

func (l *logger) rotate() {
	if l.file == nil {
		return
	}
	l.file.Close()
	for i := l.keep - 1; i >= 1; i-- {
		_ = os.Rename(fmt.Sprintf("%s.%d", l.path, i), fmt.Sprintf("%s.%d", l.path, i+1))
	}
	_ = os.Rename(l.path, l.path+".1")
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		l.file = nil
		return
	}
	l.file, l.size = f, 0
}

func (l *logger) write(level Level, source, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if level < l.minLevel {
		return
	}
	now := time.Now()
	e := Entry{Time: now, Level: level.String(), Source: source, Message: msg}
	l.ring[l.ringPos] = e
	l.ringPos = (l.ringPos + 1) % len(l.ring)
	if l.ringPos == 0 {
		l.ringFull = true
	}
	line := fmt.Sprintf("%s [%-5s] %-8s %s\n", now.Format("2006-01-02 15:04:05.000"), e.Level, source, msg)
	if l.console != nil {
		_, _ = io.WriteString(l.console, line)
	}
	if l.file != nil {
		n, _ := l.file.WriteString(line)
		l.size += int64(n)
		if l.size > l.maxSize {
			l.rotate()
		}
	}
}

// Logf writes a formatted entry.
// Localized errors among args are written in English, whatever language
// the interface uses.
func Logf(level Level, source, format string, args ...any) {
	std.write(level, source, strings.TrimRight(fmt.Sprintf(format, i18n.ArgsIn(i18n.EN, args)...), "\r\n"))
}

// Debugf logs at debug level.
func Debugf(source, format string, args ...any) { Logf(Debug, source, format, args...) }

// Infof logs at info level.
func Infof(source, format string, args ...any) { Logf(Info, source, format, args...) }

// Warnf logs at warning level.
func Warnf(source, format string, args ...any) { Logf(Warn, source, format, args...) }

// Errorf logs at error level.
func Errorf(source, format string, args ...any) { Logf(Error, source, format, args...) }

// Recent returns up to n most recent entries, oldest first.
func Recent(n int) []Entry {
	std.mu.Lock()
	defer std.mu.Unlock()
	var all []Entry
	if std.ringFull {
		all = append(all, std.ring[std.ringPos:]...)
	}
	all = append(all, std.ring[:std.ringPos]...)
	if n > 0 && len(all) > n {
		all = all[len(all)-n:]
	}
	out := make([]Entry, len(all))
	copy(out, all)
	return out
}

// Path returns the current log file path.
func Path() string {
	std.mu.Lock()
	defer std.mu.Unlock()
	return std.path
}
