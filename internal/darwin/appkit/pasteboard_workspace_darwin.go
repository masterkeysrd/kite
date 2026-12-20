//go:build darwin

package appkit

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

func GeneralPasteboard() Pasteboard {
	if EnsureInitialized() != nil {
		return Pasteboard{}
	}
	return Pasteboard{foundation.Send0(clsNSPasteboard, selGeneralPasteboard)}
}

func NewUniquePasteboard() Pasteboard {
	if EnsureInitialized() != nil {
		return Pasteboard{}
	}
	return Pasteboard{foundation.Send0(clsNSPasteboard, selUniquePasteboard)}
}

func (p Pasteboard) Types() []string {
	array := foundation.ArrayFromID(foundation.Send0(p.id, selTypes))
	types := make([]string, array.Count())
	for i := range types {
		types[i] = foundation.StringFromID(array.ObjectAt(i)).GoString()
	}
	return types
}

func (p Pasteboard) StringForType(uti string) (string, bool) {
	id := foundation.Send1(p.id, selStringForType, uintptr(foundation.NewString(uti).ID()))
	return foundation.StringFromID(id).GoString(), id != 0
}

func (p Pasteboard) DataForType(uti string) ([]byte, bool) {
	id := foundation.Send1(p.id, selDataForType, uintptr(foundation.NewString(uti).ID()))
	data := foundation.DataFromID(id)
	return data.Bytes(), !data.IsNil()
}

// ChangeCount returns the pasteboard's change count, which grows with every
// change to its contents. Reading it touches no payload.
func (p Pasteboard) ChangeCount() int {
	return int(foundation.Send0(p.id, selChangeCount))
}

// ClearContents starts a new item before setting its representations.
func (p Pasteboard) ClearContents() {
	foundation.Send0(p.id, selClearContents)
}

func (p Pasteboard) SetStringForType(text, uti string) bool {
	value := foundation.NewString(text)
	if value.ID() == 0 {
		return false
	}
	kind := foundation.NewString(uti)
	if kind.ID() == 0 {
		return false
	}
	return uint8(foundation.Send2(p.id, selSetStringForType, uintptr(value.ID()), uintptr(kind.ID()))) != 0
}

func (p Pasteboard) SetDataForType(data []byte, uti string) bool {
	value := foundation.NewData(data)
	kind := foundation.NewString(uti)
	if value.IsNil() || kind.ID() == 0 {
		return false
	}
	return uint8(foundation.Send2(p.id, selSetDataForType, uintptr(value.ID()), uintptr(kind.ID()))) != 0
}

func SharedWorkspace() (Workspace, error) {
	if err := EnsureInitialized(); err != nil {
		return Workspace{}, err
	}
	id := foundation.Send0(clsNSWorkspace, selSharedWorkspace)
	if id == 0 {
		return Workspace{}, errors.New("appkit: shared workspace unavailable")
	}
	return Workspace{id}, nil
}

func (w Workspace) OpenURL(url foundation.URL) bool {
	return !url.IsNil() && uint8(foundation.Send1(w.id, selOpenURL, uintptr(url.ID()))) != 0
}

func (w Workspace) SelectFileInFinder(fileURL foundation.URL) error {
	if w.id == 0 || fileURL.IsNil() {
		return errors.New("appkit: Finder selection requires workspace and file URL")
	}
	urls := foundation.NewArrayWithObject(fileURL.ID())
	foundation.Send1(w.id, selSelectURLs, uintptr(urls.ID()))
	return nil
}
