//go:build darwin

package cocoa

import (
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/gfx/backend"
)

const terminateCancel uint64 = 0

var (
	appDelegateClass objc.Class
	appDelegates     = map[objc.ID]*App{}

	selApplicationShouldTerminate = objc.RegisterName("applicationShouldTerminate:")
	selNew                        = objc.RegisterName("new")
)

func registerAppDelegate() error {
	var err error
	appDelegateClass, err = objc.RegisterClass(
		"KiteGfxAppDelegate",
		objc.GetClass("NSObject"),
		nil,
		nil,
		[]objc.MethodDef{{
			Cmd: selApplicationShouldTerminate,
			Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) uint64 {
				if a := appDelegates[self]; a != nil {
					a.requestQuit()
				}
				return terminateCancel
			},
		}},
	)
	return err
}

// installDelegate makes a the application delegate: the OS asking the
// application to terminate (the Dock menu, logging out) is cancelled and
// reported as a [backend.RawQuitRequestEvent], and the app decides.
func (a *App) installDelegate() {
	if appDelegateClass == 0 {
		return
	}
	a.delegate = objc.ID(appDelegateClass).Send(selNew)
	appDelegates[a.delegate] = a
	a.nativeApp.SetDelegateID(a.delegate)
}

func (a *App) requestQuit() {
	a.events.send(0, &backend.RawQuitRequestEvent{})
	a.Wake()
}
