package main

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// singleInstance takes a named mutex so only one client runs per user session.
func singleInstance() (func(), bool) {
	name, _ := windows.UTF16PtrFromString(`Local\TradeDistrictClient`)
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return nil, false
	}
	if err != nil {
		return func() {}, true // cannot tell; run anyway
	}
	return func() { windows.CloseHandle(h) }, true
}

func openBrowser(url string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func showError(msg string) {
	t, _ := windows.UTF16PtrFromString("Trade District")
	m, _ := windows.UTF16PtrFromString(msg)
	windows.MessageBox(0, m, t, windows.MB_OK|windows.MB_ICONERROR)
}
