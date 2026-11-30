package main

import (
	"syscall"
	"unsafe"
)

// ---------------------------------------------------------------- DLL / 함수

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	winspool = syscall.NewLazyDLL("winspool.drv")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	pRegisterClassExW     = user32.NewProc("RegisterClassExW")
	pCreateWindowExW      = user32.NewProc("CreateWindowExW")
	pDefWindowProcW       = user32.NewProc("DefWindowProcW")
	pDestroyWindow        = user32.NewProc("DestroyWindow")
	pGetMessageW          = user32.NewProc("GetMessageW")
	pPeekMessageW         = user32.NewProc("PeekMessageW")
	pTranslateMessage     = user32.NewProc("TranslateMessage")
	pDispatchMessageW     = user32.NewProc("DispatchMessageW")
	pIsDialogMessageW     = user32.NewProc("IsDialogMessageW")
	pPostQuitMessage      = user32.NewProc("PostQuitMessage")
	pPostMessageW         = user32.NewProc("PostMessageW")
	pSendMessageW         = user32.NewProc("SendMessageW")
	pShowWindow           = user32.NewProc("ShowWindow")
	pUpdateWindow         = user32.NewProc("UpdateWindow")
	pInvalidateRect       = user32.NewProc("InvalidateRect")
	pBeginPaint           = user32.NewProc("BeginPaint")
	pEndPaint             = user32.NewProc("EndPaint")
	pGetClientRect        = user32.NewProc("GetClientRect")
	pGetWindowRect        = user32.NewProc("GetWindowRect")
	pMoveWindow           = user32.NewProc("MoveWindow")
	pSetScrollInfo        = user32.NewProc("SetScrollInfo")
	pLoadCursorW          = user32.NewProc("LoadCursorW")
	pLoadIconW            = user32.NewProc("LoadIconW")
	pSetCursor            = user32.NewProc("SetCursor")
	pMessageBoxW          = user32.NewProc("MessageBoxW")
	pCreateMenu           = user32.NewProc("CreateMenu")
	pCreatePopupMenu      = user32.NewProc("CreatePopupMenu")
	pAppendMenuW          = user32.NewProc("AppendMenuW")
	pSetMenu              = user32.NewProc("SetMenu")
	pEnableMenuItem       = user32.NewProc("EnableMenuItem")
	pGetDC                = user32.NewProc("GetDC")
	pReleaseDC            = user32.NewProc("ReleaseDC")
	pSetFocus             = user32.NewProc("SetFocus")
	pGetKeyState          = user32.NewProc("GetKeyState")
	pEnableWindow         = user32.NewProc("EnableWindow")
	pSetWindowTextW       = user32.NewProc("SetWindowTextW")
	pGetWindowTextW       = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	pGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	pSystemParametersInfo = user32.NewProc("SystemParametersInfoW")
	pFillRect             = user32.NewProc("FillRect")
	pSetForegroundWindow  = user32.NewProc("SetForegroundWindow")
	pGetDlgItem           = user32.NewProc("GetDlgItem")
	pSetProcessDPIAware   = user32.NewProc("SetProcessDPIAware")
	pIsWindowEnabled      = user32.NewProc("IsWindowEnabled")
	pGetParent            = user32.NewProc("GetParent")
	pSetWindowLongW       = user32.NewProc("SetWindowLongW")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pStretchDIBits          = gdi32.NewProc("StretchDIBits")
	pSetStretchBltMode      = gdi32.NewProc("SetStretchBltMode")
	pSetBrushOrgEx          = gdi32.NewProc("SetBrushOrgEx")
	pSetMapMode             = gdi32.NewProc("SetMapMode")
	pSetWindowExtEx         = gdi32.NewProc("SetWindowExtEx")
	pSetViewportExtEx       = gdi32.NewProc("SetViewportExtEx")
	pSetViewportOrgEx       = gdi32.NewProc("SetViewportOrgEx")
	pSetWindowOrgEx         = gdi32.NewProc("SetWindowOrgEx")
	pCreateFontIndirectW    = gdi32.NewProc("CreateFontIndirectW")
	pGetTextMetricsW        = gdi32.NewProc("GetTextMetricsW")
	pGetCharWidth32W        = gdi32.NewProc("GetCharWidth32W")
	pGetTextExtentPoint32W  = gdi32.NewProc("GetTextExtentPoint32W")
	pExtTextOutW            = gdi32.NewProc("ExtTextOutW")
	pSetTextAlign           = gdi32.NewProc("SetTextAlign")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pExtCreatePen           = gdi32.NewProc("ExtCreatePen")
	pCreatePen              = gdi32.NewProc("CreatePen")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pGetStockObject         = gdi32.NewProc("GetStockObject")
	pEllipse                = gdi32.NewProc("Ellipse")
	pPolygon                = gdi32.NewProc("Polygon")
	pPolyline               = gdi32.NewProc("Polyline")
	pMoveToEx               = gdi32.NewProc("MoveToEx")
	pLineTo                 = gdi32.NewProc("LineTo")
	pRectangle              = gdi32.NewProc("Rectangle")
	pSaveDC                 = gdi32.NewProc("SaveDC")
	pRestoreDC              = gdi32.NewProc("RestoreDC")
	pIntersectClipRect      = gdi32.NewProc("IntersectClipRect")
	pGetDeviceCaps          = gdi32.NewProc("GetDeviceCaps")
	pCreateDCW              = gdi32.NewProc("CreateDCW")
	pStartDocW              = gdi32.NewProc("StartDocW")
	pEndDoc                 = gdi32.NewProc("EndDoc")
	pAbortDoc               = gdi32.NewProc("AbortDoc")
	pStartPage              = gdi32.NewProc("StartPage")
	pEndPage                = gdi32.NewProc("EndPage")
	pResetDCW               = gdi32.NewProc("ResetDCW")
	pEnumFontFamiliesExW    = gdi32.NewProc("EnumFontFamiliesExW")
	pSetWinMetaFileBits     = gdi32.NewProc("SetWinMetaFileBits")
	pSetEnhMetaFileBits     = gdi32.NewProc("SetEnhMetaFileBits")
	pPlayEnhMetaFile        = gdi32.NewProc("PlayEnhMetaFile")
	pDeleteEnhMetaFile      = gdi32.NewProc("DeleteEnhMetaFile")
	pCreateFontW            = gdi32.NewProc("CreateFontW")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	pMulDiv           = kernel32.NewProc("MulDiv")

	pGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")

	pEnumPrintersW       = winspool.NewProc("EnumPrintersW")
	pGetDefaultPrinterW  = winspool.NewProc("GetDefaultPrinterW")
	pOpenPrinterW        = winspool.NewProc("OpenPrinterW")
	pClosePrinter        = winspool.NewProc("ClosePrinter")
	pDocumentPropertiesW = winspool.NewProc("DocumentPropertiesW")
	pDeviceCapabilitiesW = winspool.NewProc("DeviceCapabilitiesW")

	pDragAcceptFiles = shell32.NewProc("DragAcceptFiles")
	pDragQueryFileW  = shell32.NewProc("DragQueryFileW")
	pDragFinish      = shell32.NewProc("DragFinish")
)

// ---------------------------------------------------------------- 상수

const (
	WS_OVERLAPPEDWINDOW = 0x00CF0000
	WS_CHILD            = 0x40000000
	WS_VISIBLE          = 0x10000000
	WS_VSCROLL          = 0x00200000
	WS_HSCROLL          = 0x00100000
	WS_TABSTOP          = 0x00010000
	WS_GROUP            = 0x00020000
	WS_BORDER           = 0x00800000
	WS_CAPTION          = 0x00C00000
	WS_SYSMENU          = 0x00080000
	WS_POPUP            = 0x80000000
	WS_DISABLED         = 0x08000000
	WS_CLIPCHILDREN     = 0x02000000
	WS_EX_CLIENTEDGE    = 0x00000200
	WS_EX_DLGMODALFRAME = 0x00000001
	WS_EX_ACCEPTFILES   = 0x00000010

	CW_USEDEFAULT = 0x80000000

	WM_CREATE        = 0x0001
	WM_DESTROY       = 0x0002
	WM_SIZE          = 0x0005
	WM_SETFOCUS      = 0x0007
	WM_CLOSE         = 0x0010
	WM_PAINT         = 0x000F
	WM_ERASEBKGND    = 0x0014
	WM_SETCURSOR     = 0x0020
	WM_SETFONT       = 0x0030
	WM_GETMINMAXINFO = 0x0024
	WM_KEYDOWN       = 0x0100
	WM_CHAR          = 0x0102
	WM_COMMAND       = 0x0111
	WM_TIMER         = 0x0113
	WM_HSCROLL       = 0x0114
	WM_VSCROLL       = 0x0115
	WM_MOUSEWHEEL    = 0x020A
	WM_LBUTTONDOWN   = 0x0201
	WM_DROPFILES     = 0x0233
	WM_USER          = 0x0400
	WM_QUIT          = 0x0012

	BM_GETCHECK     = 0x00F0
	BM_SETCHECK     = 0x00F1
	BST_CHECKED     = 1
	BN_CLICKED      = 0
	CB_ADDSTRING    = 0x0143
	CB_GETCURSEL    = 0x0147
	CB_SETCURSEL    = 0x014E
	CB_RESETCONTENT = 0x014B
	CBN_SELCHANGE   = 1
	EM_SETSEL       = 0x00B1
	EN_CHANGE       = 0x0300

	BS_PUSHBUTTON      = 0x0
	BS_DEFPUSHBUTTON   = 0x1
	BS_AUTOCHECKBOX    = 0x3
	BS_AUTORADIOBUTTON = 0x9
	BS_GROUPBOX        = 0x7
	ES_AUTOHSCROLL     = 0x80
	ES_NUMBER          = 0x2000
	CBS_DROPDOWNLIST   = 0x3
	WS_EX_STATICEDGE   = 0x00020000
	SS_LEFT            = 0x0
	SS_CENTERIMAGE     = 0x200

	SW_SHOW          = 5
	SW_SHOWMAXIMIZED = 3

	SB_VERT          = 1
	SB_HORZ          = 0
	SIF_RANGE        = 0x1
	SIF_PAGE         = 0x2
	SIF_POS          = 0x4
	SIF_TRACKPOS     = 0x10
	SIF_ALL          = 0x17
	SB_LINEUP        = 0
	SB_LINEDOWN      = 1
	SB_PAGEUP        = 2
	SB_PAGEDOWN      = 3
	SB_THUMBPOSITION = 4
	SB_THUMBTRACK    = 5
	SB_TOP           = 6
	SB_BOTTOM        = 7

	MF_STRING    = 0x0
	MF_POPUP     = 0x10
	MF_SEPARATOR = 0x800
	MF_GRAYED    = 0x1
	MF_ENABLED   = 0x0

	MB_OK          = 0x0
	MB_OKCANCEL    = 0x1
	MB_YESNO       = 0x4
	MB_ICONERROR   = 0x10
	MB_ICONWARNING = 0x30
	MB_ICONINFO    = 0x40
	IDOK           = 1
	IDCANCEL       = 2
	IDYES          = 6

	VK_BACK      = 0x08
	VK_TAB       = 0x09
	VK_RETURN    = 0x0D
	VK_CONTROL   = 0x11
	VK_ESCAPE    = 0x1B
	VK_PRIOR     = 0x21
	VK_NEXT      = 0x22
	VK_END       = 0x23
	VK_HOME      = 0x24
	VK_LEFT      = 0x25
	VK_UP        = 0x26
	VK_RIGHT     = 0x27
	VK_DOWN      = 0x28
	VK_ADD       = 0x6B
	VK_SUBTRACT  = 0x6D
	VK_OEM_PLUS  = 0xBB
	VK_OEM_MINUS = 0xBD
	VK_F5        = 0x74

	IDC_ARROW       = 32512
	IDC_WAIT        = 32514
	IDI_APPLICATION = 32512

	COLOR_BTNFACE = 15

	// GDI
	MM_TEXT          = 1
	MM_ANISOTROPIC   = 8
	TRANSPARENT      = 1
	TA_BASELINE      = 24
	TA_LEFT          = 0
	SRCCOPY          = 0x00CC0020
	DIB_RGB_COLORS   = 0
	HALFTONE         = 4
	COLORONCOLOR     = 3
	NULL_BRUSH       = 5
	NULL_PEN         = 8
	WHITE_BRUSH      = 0
	DEFAULT_GUI_FONT = 17

	PS_SOLID       = 0
	PS_DASH        = 1
	PS_DOT         = 2
	PS_DASHDOT     = 3
	PS_DASHDOTDOT  = 4
	PS_GEOMETRIC   = 0x00010000
	PS_ENDCAP_FLAT = 0x00000200
	PS_JOIN_MITER  = 0x00002000
	BS_SOLID       = 0

	LOGPIXELSX      = 88
	LOGPIXELSY      = 90
	PHYSICALWIDTH   = 110
	PHYSICALHEIGHT  = 111
	PHYSICALOFFSETX = 112
	PHYSICALOFFSETY = 113
	HORZRES         = 8
	VERTRES         = 10

	ETO_CLIPPED = 4

	DEFAULT_CHARSET     = 1
	HANGUL_CHARSET      = 129
	OUT_TT_PRECIS       = 4
	CLIP_DEFAULT_PRECIS = 0
	ANTIALIASED_QUALITY = 4
	CLEARTYPE_QUALITY   = 5
	PROOF_QUALITY       = 2
	FW_NORMAL           = 400
	FW_BOLD             = 700

	// 인쇄
	PRINTER_ENUM_LOCAL       = 2
	PRINTER_ENUM_CONNECTIONS = 4
	DM_IN_BUFFER             = 8
	DM_IN_PROMPT             = 4
	DM_OUT_BUFFER            = 2
	DC_DUPLEX                = 7
	DC_PAPERS                = 2

	DM_ORIENTATION = 0x1
	DM_PAPERSIZE   = 0x2
	DM_PAPERLENGTH = 0x4
	DM_PAPERWIDTH  = 0x8
	DM_COPIES      = 0x100
	DM_DUPLEX      = 0x1000
	DM_COLLATE     = 0x8000

	DMORIENT_PORTRAIT  = 1
	DMORIENT_LANDSCAPE = 2
	DMDUP_SIMPLEX      = 1
	DMDUP_VERTICAL     = 2
	DMDUP_HORIZONTAL   = 3

	// DEVMODEW 필드 위치 (바이트)
	dmOffFields      = 72
	dmOffOrientation = 76
	dmOffPaperSize   = 78
	dmOffPaperLength = 80
	dmOffPaperWidth  = 82
	dmOffCopies      = 86
	dmOffDuplex      = 94
	dmOffCollate     = 100

	OFN_FILEMUSTEXIST = 0x1000
	OFN_PATHMUSTEXIST = 0x800
	OFN_HIDEREADONLY  = 0x4
	OFN_EXPLORER      = 0x80000

	PM_REMOVE = 1

	SPI_GETNONCLIENTMETRICS = 0x29
	SM_CXSCREEN             = 0
	SM_CYSCREEN             = 1
)

// ---------------------------------------------------------------- 구조체

type WNDCLASSEXW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type POINT struct{ X, Y int32 }

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

type RECT struct{ Left, Top, Right, Bottom int32 }

type PAINTSTRUCT struct {
	hdc         uintptr
	fErase      int32
	rcPaint     RECT
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type SCROLLINFO struct {
	cbSize    uint32
	fMask     uint32
	nMin      int32
	nMax      int32
	nPage     uint32
	nPos      int32
	nTrackPos int32
}

type LOGFONTW struct {
	lfHeight         int32
	lfWidth          int32
	lfEscapement     int32
	lfOrientation    int32
	lfWeight         int32
	lfItalic         byte
	lfUnderline      byte
	lfStrikeOut      byte
	lfCharSet        byte
	lfOutPrecision   byte
	lfClipPrecision  byte
	lfQuality        byte
	lfPitchAndFamily byte
	lfFaceName       [32]uint16
}

type TEXTMETRICW struct {
	tmHeight           int32
	tmAscent           int32
	tmDescent          int32
	tmInternalLeading  int32
	tmExternalLeading  int32
	tmAveCharWidth     int32
	tmMaxCharWidth     int32
	tmWeight           int32
	tmOverhang         int32
	tmDigitizedAspectX int32
	tmDigitizedAspectY int32
	tmFirstChar        uint16
	tmLastChar         uint16
	tmDefaultChar      uint16
	tmBreakChar        uint16
	tmItalic           byte
	tmUnderlined       byte
	tmStruckOut        byte
	tmPitchAndFamily   byte
	tmCharSet          byte
}

type LOGBRUSH struct {
	lbStyle uint32
	lbColor uint32
	lbHatch uintptr
}

type BITMAPINFOHEADER struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type DOCINFOW struct {
	cbSize       int32
	lpszDocName  *uint16
	lpszOutput   *uint16
	lpszDatatype *uint16
	fwType       uint32
}

type OPENFILENAMEW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	Flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	FlagsEx           uint32
}

type METAFILEPICT struct {
	mm   int32
	xExt int32
	yExt int32
	hMF  uintptr
}

type MINMAXINFO struct {
	ptReserved     POINT
	ptMaxSize      POINT
	ptMaxPosition  POINT
	ptMinTrackSize POINT
	ptMaxTrackSize POINT
}

// PRINTER_INFO_4W
type PRINTER_INFO_4 struct {
	pPrinterName *uint16
	pServerName  *uint16
	attributes   uint32
}

// NONCLIENTMETRICSW (Vista 이전 크기: iPaddedBorderWidth 제외)
type NONCLIENTMETRICSW struct {
	cbSize           uint32
	iBorderWidth     int32
	iScrollWidth     int32
	iScrollHeight    int32
	iCaptionWidth    int32
	iCaptionHeight   int32
	lfCaptionFont    LOGFONTW
	iSmCaptionWidth  int32
	iSmCaptionHeight int32
	lfSmCaptionFont  LOGFONTW
	iMenuWidth       int32
	iMenuHeight      int32
	lfMenuFont       LOGFONTW
	lfStatusFont     LOGFONTW
	lfMessageFont    LOGFONTW
}

// ---------------------------------------------------------------- 도우미

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func loword(v uintptr) int32 { return int32(int16(v & 0xFFFF)) }
func hiword(v uintptr) int32 { return int32(int16((v >> 16) & 0xFFFF)) }

func sendMessage(h uintptr, msg uint32, w, l uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(h, uintptr(msg), w, l)
	return r
}

func messageBox(h uintptr, text, title string, flags uint32) int {
	r, _, _ := pMessageBoxW.Call(h, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), uintptr(flags))
	return int(r)
}

func getWindowText(h uintptr) string {
	n, _, _ := pGetWindowTextLengthW.Call(h)
	buf := make([]uint16, n+1)
	pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func setWindowText(h uintptr, s string) {
	pSetWindowTextW.Call(h, uintptr(unsafe.Pointer(u16(s))))
}

func invalidate(h uintptr) { pInvalidateRect.Call(h, 0, 0) }

func clientRect(h uintptr) RECT {
	var r RECT
	pGetClientRect.Call(h, uintptr(unsafe.Pointer(&r)))
	return r
}

func keyDown(vk int) bool {
	r, _, _ := pGetKeyState.Call(uintptr(vk))
	return int16(r) < 0
}

func deviceCaps(hdc uintptr, idx int) int32 {
	r, _, _ := pGetDeviceCaps.Call(hdc, uintptr(idx))
	return int32(r)
}

func selectObject(hdc, obj uintptr) uintptr {
	r, _, _ := pSelectObject.Call(hdc, obj)
	return r
}

func deleteObject(obj uintptr) {
	if obj != 0 {
		pDeleteObject.Call(obj)
	}
}

func stockObject(i int) uintptr {
	r, _, _ := pGetStockObject.Call(uintptr(i))
	return r
}
