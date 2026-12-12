package wow

import "golang.org/x/sys/windows/registry"

func registryInstallPaths() []string {
	keys := []struct {
		path, value string
	}{
		{`SOFTWARE\WOW6432Node\Blizzard Entertainment\World of Warcraft`, "InstallPath"},
		{`SOFTWARE\Blizzard Entertainment\World of Warcraft`, "InstallPath"},
		{`SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\World of Warcraft`, "InstallLocation"},
		{`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\World of Warcraft`, "InstallLocation"},
	}
	var out []string
	for _, k := range keys {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, k.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		if v, _, err := key.GetStringValue(k.value); err == nil && v != "" {
			out = append(out, v)
		}
		key.Close()
	}
	return out
}
