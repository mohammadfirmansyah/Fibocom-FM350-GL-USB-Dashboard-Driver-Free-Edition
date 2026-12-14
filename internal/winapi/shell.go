package winapi

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32                = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
)

// COM identifiers of the Shell Link object.
var (
	clsidShellLink = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW  = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = windows.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// vtable slots
const (
	vtQueryInterface = 0
	vtRelease        = 2
	// IShellLinkW
	vtSetDescription      = 7
	vtSetWorkingDirectory = 9
	vtSetArguments        = 11
	vtSetIconLocation     = 17
	vtSetPath             = 20
	// IPersistFile
	vtSave = 6
)

// comCall invokes method slot of a COM object's vtable. obj points to memory
// owned by COM, never by the Go heap.
func comCall(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

// CreateShortcut writes a .lnk file with the Shell Link COM object directly
// (no script host or PowerShell involved).
func CreateShortcut(lnk, target, args, workDir, icon string, iconIndex int, desc string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}
	if r := []rune(desc); len(r) > 250 {
		desc = string(r[:250])
	}
	ptr := func(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
	pTarget, pArgs, pDir, pIcon, pDesc, pLnk := ptr(target), ptr(args), ptr(workDir), ptr(icon), ptr(desc), ptr(lnk)

	var link unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, /*CLSCTX_INPROC_SERVER*/
		uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if hr != 0 || link == nil {
		return fmt.Errorf("CoCreateInstance(ShellLink): 0x%08X", uint32(hr))
	}
	defer comCall(link, vtRelease)
	if hr := comCall(link, vtSetPath, uintptr(unsafe.Pointer(pTarget))); hr != 0 {
		return fmt.Errorf("IShellLink.SetPath: 0x%08X", uint32(hr))
	}
	comCall(link, vtSetArguments, uintptr(unsafe.Pointer(pArgs)))
	comCall(link, vtSetWorkingDirectory, uintptr(unsafe.Pointer(pDir)))
	comCall(link, vtSetIconLocation, uintptr(unsafe.Pointer(pIcon)), uintptr(iconIndex))
	comCall(link, vtSetDescription, uintptr(unsafe.Pointer(pDesc)))
	var pf unsafe.Pointer
	if hr := comCall(link, vtQueryInterface, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&pf))); hr != 0 || pf == nil {
		return fmt.Errorf("QueryInterface(IPersistFile): 0x%08X", uint32(hr))
	}
	defer comCall(pf, vtRelease)
	if err := os.MkdirAll(filepath.Dir(lnk), 0o755); err != nil {
		return err
	}
	if hr := comCall(pf, vtSave, uintptr(unsafe.Pointer(pLnk)), 1); hr != 0 {
		return fmt.Errorf("IPersistFile.Save(%s): 0x%08X", filepath.Base(lnk), uint32(hr))
	}
	runtime.KeepAlive([]*uint16{pTarget, pArgs, pDir, pIcon, pDesc, pLnk})
	return nil
}

// DeleteOnReboot asks Windows to delete a file or an empty folder at the next
// restart (MOVEFILE_DELAY_UNTIL_REBOOT; administrator only).
func DeleteOnReboot(path string) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(p, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
}

// RemoveAllOrOnReboot deletes a folder tree now; whatever cannot be deleted
// (such as the running executable) is scheduled for deletion at the next
// restart, files before their folders. It reports whether anything was
// left for the restart.
func RemoveAllOrOnReboot(dir string) (pending bool) {
	if err := os.RemoveAll(dir); err == nil {
		return false
	}
	var files, dirs []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			dirs = append(dirs, p)
		} else if os.Remove(p) != nil {
			files = append(files, p)
		}
		return nil
	})
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) }) // deepest first
	for _, f := range files {
		if DeleteOnReboot(f) == nil {
			pending = true
		}
	}
	for _, d := range dirs {
		if os.Remove(d) != nil && DeleteOnReboot(d) == nil {
			pending = true
		}
	}
	return pending
}
