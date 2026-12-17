//go:build ignore

package win32

//sys GetDoubleClickTime() (milliseconds uint32) = user32.GetDoubleClickTime
//sys deleteCanvasBrush(brush uintptr) = gdi32.DeleteObject
//sys createCanvasBrush(color uint32) (brush uintptr) = gdi32.CreateSolidBrush
//sys setClassBrush(hwnd uintptr, index int32, brush uintptr) (old uintptr) = user32.SetClassLongPtrW
//sys unregisterCanvasClass(name *uint16, instance uintptr) = user32.UnregisterClassW
