package setup

import (
	"golang.org/x/sys/windows/registry"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// userKey holds per-user preferences (HKCU).
const userKey = `Software\FM350Dashboard`

// TrayAutostart reports the per-user preference to show the tray icon at
// sign-in (default on).
func TrayAutostart() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, userKey, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("TrayAutostart")
	return err != nil || v != 0
}

// SetTrayAutostart stores the per-user tray preference.
func SetTrayAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, userKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	v := uint32(0)
	if on {
		v = 1
	}
	return k.SetDWordValue("TrayAutostart", v)
}

// UILang returns the per-user interface language (English when not set).
// The tray keeps it in step with the dashboard's language setting, so the
// window, the tray and the setup assistant start in the language last used.
func UILang() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, userKey, registry.QUERY_VALUE)
	if err != nil {
		return i18n.EN
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Language")
	if err != nil {
		return i18n.EN
	}
	return i18n.Normalize(v)
}

// SetUILang stores the per-user interface language.
func SetUILang(lang string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, userKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue("Language", i18n.Normalize(lang))
}
