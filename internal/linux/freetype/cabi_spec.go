//go:build ignore

package freetype

import "unsafe"

//gencabi:lib libfreetype.so.6 libfreetype.so
//gencabi:flags RTLD_LAZY|RTLD_LOCAL
//gencabi:struct freetypeLib
type freetypeABI interface {
	//gencabi:sym FT_Init_FreeType
	initFreeType(alibrary *uintptr) int32
	//gencabi:sym FT_New_Face
	newFace(library uintptr, filepathname *byte, faceIndex int64, aface *unsafe.Pointer) int32
	//gencabi:sym FT_New_Memory_Face
	newMemoryFace(library uintptr, fileBase *byte, fileSize int64, faceIndex int64, aface *unsafe.Pointer) int32
	//gencabi:sym FT_Done_Face
	doneFace(face unsafe.Pointer) int32

	//gencabi:addr FT_Set_Char_Size
	symSetCharSize()
	//gencabi:addr FT_Select_Size
	symSelectSize()
	//gencabi:addr FT_Set_Transform
	symSetTransform()
	//gencabi:addr FT_Load_Glyph
	symLoadGlyph()

	//gencabi:sym FT_Get_MM_Var
	//gencabi:optional
	getMMVar(face unsafe.Pointer, amaster **ftMMVar) int32
	//gencabi:sym FT_Done_MM_Var
	//gencabi:optional
	doneMMVar(library uintptr, amaster *ftMMVar) int32
	//gencabi:addr FT_Set_Var_Design_Coordinates
	//gencabi:optional
	symSetVarDesignCoords()
}
