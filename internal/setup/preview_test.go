package setup

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

// TestPreview serves the setup screen for the click test in tools/uitest. It
// is skipped unless FM350_SETUP_PREVIEW holds a duration such as 15m. The
// administrator prompt is a fake that always cancels: nothing is installed.
func TestPreview(t *testing.T) {
	d, err := time.ParseDuration(os.Getenv("FM350_SETUP_PREVIEW"))
	if err != nil {
		t.Skip("FM350_SETUP_PREVIEW is not set")
	}
	keepUILang(t)
	s := startSetupServer(t, &fakeElevate{err: winapi.ErrElevationCancelled})
	fmt.Printf("setup screen: %s#token=%s\n", s.URL(), s.Token())
	time.Sleep(d)
}
