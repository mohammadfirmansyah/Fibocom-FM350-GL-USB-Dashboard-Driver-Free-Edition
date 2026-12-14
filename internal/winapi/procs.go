package winapi

import (
	"errors"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Proc describes a running process.
type Proc struct {
	PID         uint32
	PPID        uint32
	Name        string // executable file name, e.g. "powershell.exe"
	Path        string // full image path ("" when access is denied)
	CommandLine string // "" when access is denied
}

// processCommandLineInformation is PROCESSINFOCLASS 60 (Windows 8.1+). It
// returns a UNICODE_STRING followed by the command-line characters and only
// needs PROCESS_QUERY_LIMITED_INFORMATION, so no other process memory is read.
const processCommandLineInformation = 60

// Processes lists running processes using a toolhelp snapshot. With details it
// also reads each image path and command line; elevated callers see all of
// them, standard users only their own processes.
func Processes(details bool) []Proc {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	var list []Proc
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		p := Proc{PID: pe.ProcessID, PPID: pe.ParentProcessID, Name: windows.UTF16ToString(pe.ExeFile[:])}
		if details && p.PID > 4 {
			p.Path, p.CommandLine = ProcessDetails(p.PID)
		}
		list = append(list, p)
	}
	return list
}

// ProcessDetails returns the full image path and command line of a process.
func ProcessDetails(pid uint32) (path, cmdline string) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
		path = windows.UTF16ToString(buf[:n])
	}
	cmdline = commandLine(h)
	return path, cmdline
}

func commandLine(h windows.Handle) string {
	size := uint32(2048)
	for attempt := 0; attempt < 3; attempt++ {
		raw := make([]uint64, (size+7)/8) // 8-byte aligned for UNICODE_STRING
		var need uint32
		err := windows.NtQueryInformationProcess(h, processCommandLineInformation, unsafe.Pointer(&raw[0]), uint32(len(raw)*8), &need)
		if err != nil {
			if need > size && need < 1<<20 {
				size = need
				continue
			}
			return ""
		}
		us := (*windows.NTUnicodeString)(unsafe.Pointer(&raw[0]))
		if us.Buffer == nil || us.Length == 0 {
			return ""
		}
		return windows.UTF16ToString(unsafe.Slice(us.Buffer, us.Length/2))
	}
	return ""
}

// KillTree terminates a process and all of its descendants, children first.
func KillTree(pid uint32) error {
	if pid == 0 || pid == windows.GetCurrentProcessId() {
		return errors.New("refusing to terminate this process")
	}
	procs := Processes(false)
	children := map[uint32][]uint32{}
	for _, p := range procs {
		if p.PID != p.PPID {
			children[p.PPID] = append(children[p.PPID], p.PID)
		}
	}
	var order []uint32
	seen := map[uint32]bool{}
	var walk func(uint32)
	walk = func(id uint32) {
		if seen[id] || len(seen) > 512 {
			return
		}
		seen[id] = true
		for _, c := range children[id] {
			walk(c)
		}
		order = append(order, id) // post-order: descendants before parents
	}
	walk(pid)
	var firstErr error
	self := windows.GetCurrentProcessId()
	for _, id := range order {
		if id == self {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, id)
		if err != nil {
			if id == pid && firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := windows.TerminateProcess(h, 1); err != nil && id == pid && firstErr == nil {
			firstErr = err
		}
		_, _ = windows.WaitForSingleObject(h, 3000)
		windows.CloseHandle(h)
	}
	return firstErr
}

// SameFile reports whether two paths name the same file (case-insensitive,
// cleaned); good enough for comparing image paths on NTFS.
func SameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
