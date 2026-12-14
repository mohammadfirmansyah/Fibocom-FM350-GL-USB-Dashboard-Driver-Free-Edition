// Package driverpkg embeds the MediaTek USB serial driver package
// (usb2ser_tm 3.22.43.1, WHCP signed) used by the FM350 AT/diagnostic ports
// and installs it with pnputil.
package driverpkg

import (
	"bytes"
	"embed"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

//go:embed files
var files embed.FS

// Version of the embedded driver.
const Version = "3.22.43.1"

// InfName is the original INF file name.
const InfName = "usb2ser_tm.inf"

// Extract writes the driver package to dir and returns the INF path.
func Extract(dir string) (string, error) {
	err := fs.WalkDir(files, "files", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(path, "files")
		rel = strings.TrimPrefix(rel, "/")
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		if old, err := os.ReadFile(target); err == nil && bytes.Equal(old, data) {
			return nil
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, InfName), nil
}

// pnputil returns the path to pnputil.exe (64-bit even from a 32-bit process).
func pnputil() string {
	win := os.Getenv("SystemRoot")
	if win == "" {
		win = `C:\Windows`
	}
	for _, p := range []string{filepath.Join(win, "Sysnative", "pnputil.exe"), filepath.Join(win, "System32", "pnputil.exe")} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "pnputil.exe"
}

// Run executes pnputil with args (hidden window) and returns its output.
func Run(timeout time.Duration, args ...string) (string, int, error) {
	cmd := exec.Command(pnputil(), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		return "", -1, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		code := 0
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		if err != nil && code == 0 {
			return out.String(), -1, err
		}
		return out.String(), code, nil
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		return out.String(), -1, i18n.Err("pnputil did not finish (timeout)", "pnputil tidak selesai (timeout)")
	}
}

// Install adds the embedded driver to the driver store and installs it on
// matching devices. Requires administrator rights.
func Install(workDir string) (string, error) {
	inf, err := Extract(workDir)
	if err != nil {
		return "", i18n.Errorf("extracting the driver: %w", "ekstrak driver: %w", err)
	}
	out, code, err := Run(3*time.Minute, "/add-driver", inf, "/install")
	if err != nil {
		return out, err
	}
	switch code {
	case 0, 3010: // 3010 = success, reboot required
		return out, nil
	case 259: // ERROR_NO_MORE_ITEMS: already up to date / no device needed an update
		return out, nil
	}
	return out, i18n.Errorf("pnputil failed (code %d)", "pnputil gagal (kode %d)", code)
}

// RestartDevice restarts a device by instance ID (Windows 10 2004+), falling
// back to disable/enable. Requires administrator rights.
func RestartDevice(instanceID string) error {
	out, code, err := Run(time.Minute, "/restart-device", instanceID)
	if err == nil && (code == 0 || code == 3010) {
		return nil
	}
	if _, c1, e1 := Run(time.Minute, "/disable-device", instanceID); e1 == nil && c1 == 0 {
		time.Sleep(2 * time.Second)
		if _, c2, e2 := Run(time.Minute, "/enable-device", instanceID); e2 == nil && (c2 == 0 || c2 == 3010) {
			return nil
		}
	}
	if err != nil {
		return err
	}
	return i18n.Errorf("could not restart the device (code %d): %s", "gagal memulai ulang perangkat (kode %d): %s", code, strings.TrimSpace(out))
}

// ScanDevices asks Windows to re-enumerate hardware (pnputil /scan-devices).
func ScanDevices() error {
	_, code, err := Run(time.Minute, "/scan-devices")
	if err != nil {
		return err
	}
	if code != 0 {
		return i18n.Errorf("pnputil /scan-devices code %d", "pnputil /scan-devices kode %d", code)
	}
	return nil
}
