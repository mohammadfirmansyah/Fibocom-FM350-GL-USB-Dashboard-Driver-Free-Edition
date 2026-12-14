package gui

import (
	"os"
	"regexp"
	"testing"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
)

// Reading the adapter list is harmless: DXGI only describes the hardware.
func TestDXGIAdapters(t *testing.T) {
	luid := regexp.MustCompile(`^-?\d+,\d+$`)
	for _, pref := range []int{dxgiPrefNone, dxgiPrefMinimumPower, dxgiPrefHighPerformance} {
		list, err := dxgiAdapters(pref)
		if err != nil {
			t.Skipf("DXGI is not available here: %v", err)
		}
		for _, a := range list {
			t.Logf("order %2d: %s · %s · %d MB · LUID %s", pref, a.Name, a.Vendor, a.VRAMMB, a.LUID)
			if a.Name == "" || !luid.MatchString(a.LUID) {
				t.Errorf("malformed adapter %+v", a)
			}
		}
	}
	in := currentGPU()
	if in.Error != "" {
		t.Fatal(in.Error)
	}
	fast := 0
	for _, a := range in.Adapters {
		if a.Fast {
			fast++
		}
	}
	if len(in.Adapters) > 1 && fast != 1 {
		t.Errorf("%d adapters marked fastest, want 1", fast)
	}
}

func TestGPUChoice(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir()) // never the real profile
	if err := os.MkdirAll(appinfo.UserDataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if m := loadGPUMode(); m != gpuHigh {
		t.Fatalf("default choice %q, want %q", m, gpuHigh)
	}
	if err := saveGPUMode("turbo"); err == nil {
		t.Fatal("an unknown choice was saved")
	}
	for _, m := range []string{gpuPower, gpuSystem, gpuHigh} {
		if err := saveGPUMode(m); err != nil {
			t.Fatal(err)
		}
		if got := loadGPUMode(); got != m {
			t.Fatalf("saved %q, read %q", m, got)
		}
	}
	if err := os.WriteFile(gpuFile(), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m := loadGPUMode(); m != gpuHigh {
		t.Fatalf("a damaged file gave %q, want the default", m)
	}

	reset := func() {
		gpuStart.Lock()
		gpuStart.mode, gpuStart.luid, gpuStart.custom = "", "", false
		gpuStart.Unlock()
	}
	t.Cleanup(reset)

	// a switch the user set on this PC wins
	t.Setenv(envBrowserArgs, "--use-adapter-luid=1,2")
	reset()
	applyGPUChoice()
	if !gpuStart.custom || os.Getenv(envBrowserArgs) != "--use-adapter-luid=1,2" {
		t.Fatalf("the user's switch was changed: %q", os.Getenv(envBrowserArgs))
	}

	// the fastest adapter, added to other switches of this process only
	if err := saveGPUMode(gpuHigh); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envBrowserArgs, "--disable-features=Foo")
	reset()
	applyGPUChoice()
	list, err := dxgiAdapters(dxgiPrefHighPerformance)
	if err != nil {
		t.Skipf("DXGI is not available here: %v", err)
	}
	want := "--disable-features=Foo"
	if len(list) > 1 {
		want += " --use-adapter-luid=" + list[0].LUID
	}
	if got := os.Getenv(envBrowserArgs); got != want {
		t.Fatalf("browser arguments %q, want %q", got, want)
	}

	// Windows decides: nothing added
	if err := saveGPUMode(gpuSystem); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envBrowserArgs, "")
	reset()
	applyGPUChoice()
	if got := os.Getenv(envBrowserArgs); got != "" {
		t.Fatalf("the system choice set %q", got)
	}
	if in := currentGPU(); in.Mode != gpuSystem || in.Started != gpuSystem {
		t.Fatalf("info %+v", in)
	}
}
