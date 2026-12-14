package engine

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"

	"golang.org/x/sys/windows"
)

// LegacyProcess is a running process that keeps (or is likely to keep) the
// modem's AT port open. The name is kept for API compatibility; besides the
// original "Fibocom Connect" PowerShell scripts it also covers other copies of
// this app started in console mode and well-known serial terminal tools.
type LegacyProcess struct {
	PID         int    `json:"pid"`
	Name        string `json:"name"`
	CommandLine string `json:"commandLine,omitempty"`
	Kind        string `json:"kind"`      // legacy | console | tool
	Label       string `json:"label"`     // human-readable program name
	Stoppable   bool   `json:"stoppable"` // the app may stop it for the user
}

var reLegacyCmd = regexp.MustCompile(`(?i)fibocom-connect|\\scripts\\main\.ps1|connect_with_logs\.cmd|\\connect\.cmd|\\monitor\.cmd|Fibocom Connect FM350`)

// knownSerialTools are programs that open COM ports; matched on the image
// file name (lower case, prefix match). They are reported, never terminated.
var knownSerialTools = []struct{ prefix, label string }{
	{"putty", "PuTTY"}, {"kitty", "KiTTY"}, {"ttermpro", "Tera Term"}, {"termite", "Termite"},
	{"realterm", "RealTerm"}, {"coolterm", "CoolTerm"}, {"mobaxterm", "MobaXterm"}, {"hterm", "HTerm"},
	{"docklight", "Docklight"}, {"sscom", "SSCOM"}, {"qcom", "QCOM"}, {"qnavigator", "Quectel QNavigator"},
	{"qpst", "QPST"}, {"arduino", "Arduino IDE"}, {"serialportmonitor", "Serial Port Monitor"},
	{"atcommandtester", "AT Command Tester"}, {"fibocom", "Fibocom tool"}, {"fbcom", "Fibocom tool"},
	{"mtk_atcmd", "MediaTek AT tool"}, {"modemmeta", "MediaTek META"}, {"metacore", "MediaTek META"},
	{"sp_flash_tool", "SP Flash Tool"}, {"flash_tool", "SP Flash Tool"}, {"minicom", "minicom"},
	{"picocom", "picocom"}, {"serialplot", "SerialPlot"}, {"cutecom", "CuteCom"}, {"sms-tool", "sms-tool"},
}

// FindPortHolders lists processes that may hold the modem port. Command lines
// of elevated processes are only visible to elevated callers (the service).
func FindPortHolders(includeTools bool) []LegacyProcess {
	self := windows.GetCurrentProcessId()
	selfExe := appinfo.ExePath()
	exeName := strings.ToLower(appinfo.ExeName)
	var out []LegacyProcess
	for _, p := range winapi.Processes(true) {
		if p.PID == self || p.PID <= 4 {
			continue
		}
		name := strings.ToLower(p.Name)
		cmd := p.CommandLine
		switch {
		case (name == "powershell.exe" || name == "pwsh.exe" || name == "cmd.exe") && cmd != "" &&
			reLegacyCmd.MatchString(cmd) && !strings.Contains(strings.ToLower(cmd), exeName):
			out = append(out, LegacyProcess{PID: int(p.PID), Name: p.Name, CommandLine: cmd, Kind: "legacy",
				Label: i18n.S("old \"Fibocom Connect\" script", "skrip \"Fibocom Connect\" lama"), Stoppable: true})
		case (name == exeName || winapi.SameFile(p.Path, selfExe) || winapi.SameFile(p.Path, appinfo.InstalledExe())) &&
			hasFlag(cmd, "--console") && !hasFlag(cmd, "--no-modem"):
			out = append(out, LegacyProcess{PID: int(p.PID), Name: p.Name, CommandLine: cmd, Kind: "console",
				Label: i18n.S("another copy of this app in console mode", "salinan lain aplikasi ini dalam mode konsol"), Stoppable: true})
		case includeTools:
			base := strings.TrimSuffix(name, filepath.Ext(name))
			for _, t := range knownSerialTools {
				if strings.HasPrefix(base, t.prefix) {
					out = append(out, LegacyProcess{PID: int(p.PID), Name: p.Name, Kind: "tool", Label: t.label})
					break
				}
			}
		}
	}
	return out
}

func hasFlag(cmd, flag string) bool {
	for _, f := range strings.Fields(strings.ToLower(cmd)) {
		f = strings.Trim(f, `"`)
		if f == flag || strings.HasPrefix(f, flag+"=") || f == "-"+strings.TrimPrefix(flag, "--") {
			return true
		}
	}
	return false
}

// FindLegacy lists the port holders the app may stop: the original scripts
// and console-mode copies of this app.
func FindLegacy() []LegacyProcess {
	var out []LegacyProcess
	for _, h := range FindPortHolders(false) {
		if h.Stoppable {
			out = append(out, h)
		}
	}
	return out
}

// StopLegacy terminates the given stoppable processes and their children
// (native TerminateProcess, no taskkill).
func StopLegacy(list []LegacyProcess) error {
	var firstErr error
	for _, p := range list {
		if !p.Stoppable {
			continue
		}
		if err := winapi.KillTree(uint32(p.PID)); err != nil && firstErr == nil {
			firstErr = i18n.Errorf("could not stop %s (PID %d): %v", "tidak dapat menghentikan %s (PID %d): %v", p.Label, p.PID, err)
		}
	}
	return firstErr
}

// holderSummary names the holders for a status line, e.g. "PuTTY (PID 812)".
func holderSummary(list []LegacyProcess) string {
	var parts []string
	for i, h := range list {
		if i == 3 {
			parts = append(parts, "…")
			break
		}
		parts = append(parts, h.Label+" (PID "+itoa(h.PID)+")")
	}
	return strings.Join(parts, ", ")
}
