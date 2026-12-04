//go:build darwin

package cocoa

import (
	"runtime"
	"sync"

	"github.com/masterkeysrd/kite/internal/darwin/appkit"
)

func init() {
	runtime.LockOSThread()
}

var initialize = sync.OnceValue(func() error {
	if err := appkit.EnsureInitialized(); err != nil {
		return err
	}
	return registerView()
})

func installMenu(app appkit.Application, window appkit.Window, title string) {
	bar := appkit.NewMenu("")
	defer bar.Release()

	applicationMenu := appkit.NewMenu(title)
	defer applicationMenu.Release()

	windowsMenu := appkit.NewMenu("Window")
	defer windowsMenu.Release()

	bar.
		AddItem(title, 0, "").
		SetSubmenu(applicationMenu)

	bar.
		AddItem("Window", 0, "").
		SetSubmenu(windowsMenu)

	applicationMenu.
		AddItem("Quit "+title, appkit.ActionClose, "q").
		SetTarget(window)

	windowsMenu.
		AddItem("Minimize", appkit.ActionMinimize, "m").
		SetTarget(window)

	windowsMenu.
		AddItem("Close", appkit.ActionClose, "w").
		SetTarget(window)

	app.SetMainMenu(bar)
	app.SetWindowsMenu(windowsMenu)
}
