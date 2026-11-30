// HWP/HWPX 뷰어 (윈도우). 인쇄에 최적화, 저사양(램 2GB) 대상.
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"unsafe"

	"hwpviewer/doc"
	"hwpviewer/docload"
	"hwpviewer/layout"
)

const appTitle = "HWP 뷰어"

// 명령 ID
const (
	idOpen = 100 + iota
	idPrint
	idExit
	idZoomIn
	idZoomOut
	idZoom100
	idFitWidth
	idFitPage
	idPrevPage
	idNextPage
	idFirstPage
	idLastPage
	idAbout
	idPageEdit
)

func init() { runtime.LockOSThread() }

type pageCacheEntry struct {
	hbmp uintptr
	w, h int
	age  int
}

type app struct {
	hinst     uintptr
	hwnd      uintptr
	view      uintptr
	status    uintptr
	pageEdit  uintptr
	pageLabel uintptr
	buttons   []uintptr
	uiFont    uintptr

	path  string
	doc   *doc.Document
	pages []*layout.Page

	dpi     int
	zoom    float64
	fitMode int // 0 사용자, 1 폭 맞춤, 2 쪽 맞춤
	scrollX int
	scrollY int
	tops    []int // 쪽 위치 (픽셀, 현재 배율)
	totalH  int
	maxW    int

	measurer *gdiMeasurer
	images   *imageCache
	cache    map[int]*pageCacheEntry
	cacheAge int

	backDC  uintptr
	backBmp uintptr
	backW   int
	backH   int

	toolbarH int
	statusH  int

	print printSettings
}

var theApp *app

const pageGap = 12 // 쪽 사이 간격 (96dpi 기준 픽셀)

func (a *app) px(v int) int { return v * a.dpi / 96 }

func main() {
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(384 << 20)
	pSetProcessDPIAware.Call()
	a := &app{zoom: 1, fitMode: 1, cache: map[int]*pageCacheEntry{}}
	theApp = a
	a.print = defaultPrintSettings()
	hdc, _, _ := pGetDC.Call(0)
	a.dpi = int(deviceCaps(hdc, LOGPIXELSY))
	pReleaseDC.Call(0, hdc)
	if a.dpi <= 0 {
		a.dpi = 96
	}
	loadInstalledFonts()
	a.measurer = newMeasurer()
	a.images = newImageCache(48<<20, 2000)
	a.hinst, _, _ = pGetModuleHandleW.Call(0)
	a.createUIFont()
	registerClasses(a.hinst)
	a.createMainWindow()
	if len(os.Args) > 1 {
		a.open(os.Args[1])
	}
	var msg MSG
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if msg.Message == WM_KEYDOWN && a.handleAccel(&msg) {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (a *app) createUIFont() {
	var ncm NONCLIENTMETRICSW
	ncm.cbSize = uint32(unsafe.Sizeof(ncm))
	r, _, _ := pSystemParametersInfo.Call(SPI_GETNONCLIENTMETRICS, uintptr(ncm.cbSize), uintptr(unsafe.Pointer(&ncm)), 0)
	if r != 0 {
		lf := ncm.lfMessageFont
		// 한글이 보이는 화면 글꼴 선택
		face := ""
		for _, f := range []string{"맑은 고딕", "Malgun Gothic", "굴림", "Gulim", "돋움", "Dotum", "나눔고딕", "NanumGothic"} {
			if fontInstalled(f) {
				face = f
				break
			}
		}
		if face == "" && len(koreanFonts) > 0 {
			face = koreanFonts[0]
		}
		if face != "" {
			lf.lfFaceName = [32]uint16{}
			copy(lf.lfFaceName[:31], syscall.StringToUTF16(face))
			lf.lfCharSet = DEFAULT_CHARSET
		}
		a.uiFont = createFont(&lf)
	} else {
		a.uiFont = stockObject(DEFAULT_GUI_FONT)
	}
}

// ---------------------------------------------------------------- 창 클래스

var wndProcCB uintptr

func registerClasses(hinst uintptr) {
	wndProcCB = syscall.NewCallback(wndProc)
	cur, _, _ := pLoadCursorW.Call(0, IDC_ARROW)
	icon, _, _ := pLoadIconW.Call(0, IDI_APPLICATION)
	for _, c := range []struct {
		name string
		bg   uintptr
	}{{"HwpViewerMain", COLOR_BTNFACE + 1}, {"HwpViewerView", 0}, {"HwpViewerDlg", COLOR_BTNFACE + 1}} {
		wc := WNDCLASSEXW{lpfnWndProc: wndProcCB, hInstance: hinst, hCursor: cur, hIcon: icon,
			hbrBackground: c.bg, lpszClassName: u16(c.name)}
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		wc.style = 0x0003 // CS_HREDRAW|CS_VREDRAW
		pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	}
}

// 창 핸들 → 처리기
var handlers = map[uintptr]func(hwnd uintptr, msg uint32, w, l uintptr) (uintptr, bool){}
var pendingHandler func(hwnd uintptr, msg uint32, w, l uintptr) (uintptr, bool)

func wndProc(hwnd uintptr, msg uintptr, w, l uintptr) uintptr {
	h, ok := handlers[hwnd]
	if !ok && pendingHandler != nil {
		handlers[hwnd] = pendingHandler
		h, ok = pendingHandler, true
		pendingHandler = nil
	}
	if ok {
		if r, done := h(hwnd, uint32(msg), w, l); done {
			return r
		}
	}
	if uint32(msg) == WM_DESTROY {
		delete(handlers, hwnd)
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, w, l)
	return r
}

func createWindow(exStyle uint32, class, title string, style uint32, x, y, w, h int, parent, id uintptr,
	handler func(uintptr, uint32, uintptr, uintptr) (uintptr, bool)) uintptr {
	pendingHandler = handler
	hwnd, _, _ := pCreateWindowExW.Call(uintptr(exStyle), uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16(title))),
		uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, id, theApp.hinst, 0)
	pendingHandler = nil
	if handler != nil && hwnd != 0 {
		handlers[hwnd] = handler
	}
	return hwnd
}

func (a *app) control(class, text string, style uint32, x, y, w, h int, parent uintptr, id int) uintptr {
	hw := createWindow(0, class, text, WS_CHILD|WS_VISIBLE|style, x, y, w, h, parent, uintptr(id), nil)
	sendMessage(hw, WM_SETFONT, a.uiFont, 1)
	return hw
}

// ---------------------------------------------------------------- 주 창

func (a *app) createMainWindow() {
	cw := -0x80000000 // CW_USEDEFAULT
	a.hwnd = createWindow(WS_EX_ACCEPTFILES, "HwpViewerMain", appTitle, WS_OVERLAPPEDWINDOW|WS_CLIPCHILDREN,
		cw, cw, a.px(900), a.px(800), 0, 0, a.mainProc)
	a.buildMenu()
	a.toolbarH = a.px(34)
	a.statusH = a.px(22)
	type tb struct {
		text string
		id   int
		w    int
	}
	x := a.px(4)
	for _, b := range []tb{{"열기", idOpen, 56}, {"인쇄", idPrint, 56}, {"", 0, 10}, {"◀", idPrevPage, 32}, {"▶", idNextPage, 32}} {
		if b.id == 0 {
			x += a.px(b.w)
			continue
		}
		h := a.control("BUTTON", b.text, BS_PUSHBUTTON, x, a.px(4), a.px(b.w), a.px(26), a.hwnd, b.id)
		a.buttons = append(a.buttons, h)
		x += a.px(b.w) + a.px(3)
	}
	a.pageEdit = createWindow(WS_EX_CLIENTEDGE, "EDIT", "", WS_CHILD|WS_VISIBLE|ES_NUMBER|ES_AUTOHSCROLL, x, a.px(6), a.px(44), a.px(22), a.hwnd, idPageEdit, nil)
	sendMessage(a.pageEdit, WM_SETFONT, a.uiFont, 1)
	x += a.px(46)
	a.pageLabel = a.control("STATIC", "/ 0", SS_LEFT|SS_CENTERIMAGE, x, a.px(6), a.px(60), a.px(22), a.hwnd, 0)
	x += a.px(64)
	for _, b := range []tb{{"－", idZoomOut, 32}, {"＋", idZoomIn, 32}, {"폭 맞춤", idFitWidth, 70}, {"쪽 맞춤", idFitPage, 70}} {
		h := a.control("BUTTON", b.text, BS_PUSHBUTTON, x, a.px(4), a.px(b.w), a.px(26), a.hwnd, b.id)
		a.buttons = append(a.buttons, h)
		x += a.px(b.w) + a.px(3)
	}
	a.view = createWindow(WS_EX_CLIENTEDGE, "HwpViewerView", "", WS_CHILD|WS_VISIBLE|WS_VSCROLL|WS_HSCROLL, 0, 0, 10, 10, a.hwnd, 0, a.viewProc)
	a.status = a.control("STATIC", " 파일을 여세요 (Ctrl+O) — 파일을 끌어다 놓아도 됩니다", SS_LEFT|SS_CENTERIMAGE, 0, 0, 10, 10, a.hwnd, 0)
	pDragAcceptFiles.Call(a.hwnd, 1)
	pShowWindow.Call(a.hwnd, SW_SHOW)
	pUpdateWindow.Call(a.hwnd)
	a.layoutChildren()
}

func (a *app) buildMenu() {
	bar, _, _ := pCreateMenu.Call()
	file, _, _ := pCreatePopupMenu.Call()
	add := func(m uintptr, id int, s string) {
		pAppendMenuW.Call(m, MF_STRING, uintptr(id), uintptr(unsafe.Pointer(u16(s))))
	}
	add(file, idOpen, "열기(&O)...\tCtrl+O")
	add(file, idPrint, "인쇄(&P)...\tCtrl+P")
	pAppendMenuW.Call(file, MF_SEPARATOR, 0, 0)
	add(file, idExit, "끝내기(&X)")
	view, _, _ := pCreatePopupMenu.Call()
	add(view, idZoomIn, "확대(&I)\tCtrl++")
	add(view, idZoomOut, "축소(&O)\tCtrl+-")
	add(view, idZoom100, "실제 크기 100%\tCtrl+0")
	add(view, idFitWidth, "폭 맞춤(&W)")
	add(view, idFitPage, "쪽 맞춤(&P)")
	pAppendMenuW.Call(view, MF_SEPARATOR, 0, 0)
	add(view, idFirstPage, "첫 쪽\tCtrl+Home")
	add(view, idPrevPage, "이전 쪽\tPgUp")
	add(view, idNextPage, "다음 쪽\tPgDn")
	add(view, idLastPage, "마지막 쪽\tCtrl+End")
	help, _, _ := pCreatePopupMenu.Call()
	add(help, idAbout, "프로그램 정보(&A)")
	pAppendMenuW.Call(bar, MF_POPUP, file, uintptr(unsafe.Pointer(u16("파일(&F)"))))
	pAppendMenuW.Call(bar, MF_POPUP, view, uintptr(unsafe.Pointer(u16("보기(&V)"))))
	pAppendMenuW.Call(bar, MF_POPUP, help, uintptr(unsafe.Pointer(u16("도움말(&H)"))))
	pSetMenu.Call(a.hwnd, bar)
}

func (a *app) layoutChildren() {
	rc := clientRect(a.hwnd)
	w, h := int(rc.Right), int(rc.Bottom)
	pMoveWindow.Call(a.view, 0, uintptr(a.toolbarH), uintptr(w), uintptr(maxInt(1, h-a.toolbarH-a.statusH)), 1)
	pMoveWindow.Call(a.status, 0, uintptr(h-a.statusH), uintptr(w), uintptr(a.statusH), 1)
}

func (a *app) handleAccel(m *MSG) bool {
	ctrl := keyDown(VK_CONTROL)
	vk := int(m.WParam)
	// 쪽 번호 입력 칸에서 Enter
	if m.Hwnd == a.pageEdit && vk == VK_RETURN {
		var n int
		fmt.Sscan(getWindowText(a.pageEdit), &n)
		a.gotoPage(n - 1)
		pSetFocus.Call(a.view)
		return true
	}
	if !ctrl {
		return false
	}
	switch vk {
	case 'O':
		a.command(idOpen)
	case 'P':
		a.command(idPrint)
	case VK_ADD, VK_OEM_PLUS:
		a.command(idZoomIn)
	case VK_SUBTRACT, VK_OEM_MINUS:
		a.command(idZoomOut)
	case '0':
		a.command(idZoom100)
	case VK_HOME:
		a.command(idFirstPage)
	case VK_END:
		a.command(idLastPage)
	default:
		return false
	}
	return true
}

func (a *app) mainProc(hwnd uintptr, msg uint32, w, l uintptr) (uintptr, bool) {
	switch msg {
	case WM_SIZE:
		if a.view != 0 {
			a.layoutChildren()
		}
		return 0, true
	case WM_SETFOCUS:
		if a.view != 0 {
			pSetFocus.Call(a.view)
		}
		return 0, true
	case WM_COMMAND:
		id := int(w & 0xFFFF)
		code := (w >> 16) & 0xFFFF
		if id == idPageEdit {
			return 0, true
		}
		if code == BN_CLICKED || l == 0 {
			a.command(id)
			if l != 0 {
				pSetFocus.Call(a.view)
			}
		}
		return 0, true
	case WM_DROPFILES:
		buf := make([]uint16, 1024)
		pDragQueryFileW.Call(w, 0, uintptr(unsafe.Pointer(&buf[0])), 1024)
		pDragFinish.Call(w)
		a.open(syscall.UTF16ToString(buf))
		return 0, true
	case WM_GETMINMAXINFO:
		mm := *(**MINMAXINFO)(unsafe.Pointer(&l)) // 운영체제가 준 포인터
		mm.ptMinTrackSize = POINT{int32(a.px(420)), int32(a.px(300))}
		return 0, true
	case WM_DESTROY:
		pPostQuitMessage.Call(0)
		return 0, true
	}
	return 0, false
}

func (a *app) command(id int) {
	switch id {
	case idOpen:
		if p := openFileDialog(a.hwnd); p != "" {
			a.open(p)
		}
	case idPrint:
		if len(a.pages) == 0 {
			messageBox(a.hwnd, "먼저 문서를 여세요.", appTitle, MB_ICONINFO)
			return
		}
		a.showPrintDialog()
	case idExit:
		pDestroyWindow.Call(a.hwnd)
	case idZoomIn:
		a.setZoom(a.zoom * 1.2)
	case idZoomOut:
		a.setZoom(a.zoom / 1.2)
	case idZoom100:
		a.setZoom(1)
	case idFitWidth:
		a.fitMode = 1
		a.relayout(true)
	case idFitPage:
		a.fitMode = 2
		a.relayout(true)
	case idPrevPage:
		a.gotoPage(a.currentPage() - 1)
	case idNextPage:
		a.gotoPage(a.currentPage() + 1)
	case idFirstPage:
		a.gotoPage(0)
	case idLastPage:
		a.gotoPage(len(a.pages) - 1)
	case idAbout:
		messageBox(a.hwnd, "HWP 뷰어\n\n한글(HWP 5.0, HWPX) 문서 보기 및 인쇄 전용 프로그램\n양면 인쇄 / 수동 양면 인쇄 지원\n\n단축키: Ctrl+O 열기, Ctrl+P 인쇄, Ctrl+ +/- 확대/축소, PgUp/PgDn 쪽 이동", appTitle, MB_ICONINFO)
	}
}

// ---------------------------------------------------------------- 문서 열기

func (a *app) open(path string) {
	wait, _, _ := pLoadCursorW.Call(0, IDC_WAIT)
	old, _, _ := pSetCursor.Call(wait)
	setWindowText(a.status, " 여는 중... "+filepath.Base(path))
	pUpdateWindow.Call(a.status)
	d, err := docload.Load(path)
	var pages []*layout.Page
	if err == nil {
		pages, err = safeLayout(d, a.measurer)
	}
	pSetCursor.Call(old)
	if err != nil {
		messageBox(a.hwnd, "문서를 열 수 없습니다.\n\n"+path+"\n\n"+err.Error(), appTitle, MB_ICONERROR)
		a.updateStatus()
		return
	}
	a.clearCache()
	a.images.clear()
	a.doc, a.pages, a.path = d, pages, path
	a.scrollX, a.scrollY = 0, 0
	setWindowText(a.hwnd, filepath.Base(path)+" - "+appTitle)
	setWindowText(a.pageLabel, fmt.Sprintf("/ %d", len(pages)))
	runtime.GC()
	debug.FreeOSMemory()
	a.relayout(false)
}

func safeLayout(d *doc.Document, m layout.Measurer) (pages []*layout.Page, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("쪽 배치 중 오류: %v", r)
		}
	}()
	pages = layout.Layout(d, m)
	if len(pages) == 0 {
		err = fmt.Errorf("표시할 쪽이 없습니다")
	}
	return
}

func openFileDialog(owner uintptr) string {
	buf := make([]uint16, 4096)
	filter := "한글 문서 (*.hwp, *.hwpx)\x00*.hwp;*.hwpx\x00모든 파일 (*.*)\x00*.*\x00\x00"
	fu := syscall.StringToUTF16(filter) // 내부 NUL 포함
	var ofn OPENFILENAMEW
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.hwndOwner = owner
	ofn.lpstrFilter = &fu[0]
	ofn.lpstrFile = &buf[0]
	ofn.nMaxFile = uint32(len(buf))
	ofn.Flags = OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST | OFN_HIDEREADONLY | OFN_EXPLORER
	ofn.lpstrTitle = u16("한글 문서 열기")
	r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// ---------------------------------------------------------------- 배치/스크롤

func (a *app) scale() float64 { return float64(a.dpi) * a.zoom / 7200 }

func (a *app) relayout(keepPos bool) {
	cur := a.currentPage()
	rc := clientRect(a.view)
	cw, ch := int(rc.Right), int(rc.Bottom)
	if len(a.pages) > 0 && a.fitMode != 0 && cw > 50 && ch > 50 {
		var maxW, maxH int32
		for _, p := range a.pages {
			if p.W > maxW {
				maxW = p.W
			}
			if p.H > maxH {
				maxH = p.H
			}
		}
		margin := float64(a.px(pageGap) * 2)
		zw := (float64(cw) - margin) / (float64(maxW) * float64(a.dpi) / 7200)
		zh := (float64(ch) - margin) / (float64(maxH) * float64(a.dpi) / 7200)
		z := zw
		if a.fitMode == 2 && zh < zw {
			z = zh
		}
		a.zoom = clampF(z, 0.1, 8)
	}
	s := a.scale()
	gap := a.px(pageGap)
	a.tops = a.tops[:0]
	y := gap
	a.maxW = 0
	for _, p := range a.pages {
		a.tops = append(a.tops, y)
		y += int(float64(p.H)*s) + gap
		if w := int(float64(p.W) * s); w > a.maxW {
			a.maxW = w
		}
	}
	a.totalH = y
	a.clearCache()
	if keepPos && cur >= 0 && cur < len(a.tops) {
		a.scrollY = a.tops[cur] - gap
	}
	a.updateScroll()
	invalidate(a.view)
	a.updateStatus()
}

func (a *app) updateScroll() {
	rc := clientRect(a.view)
	cw, ch := int(rc.Right), int(rc.Bottom)
	maxY := a.totalH - ch
	if maxY < 0 {
		maxY = 0
	}
	a.scrollY = clampI(a.scrollY, 0, maxY)
	contentW := a.maxW + 2*a.px(pageGap)
	maxX := contentW - cw
	if maxX < 0 {
		maxX = 0
	}
	a.scrollX = clampI(a.scrollX, 0, maxX)
	si := SCROLLINFO{fMask: SIF_ALL, nMin: 0, nMax: int32(maxInt(a.totalH-1, 0)), nPage: uint32(ch), nPos: int32(a.scrollY)}
	si.cbSize = uint32(unsafe.Sizeof(si))
	pSetScrollInfo.Call(a.view, SB_VERT, uintptr(unsafe.Pointer(&si)), 1)
	si2 := SCROLLINFO{fMask: SIF_ALL, nMin: 0, nMax: int32(maxInt(contentW-1, 0)), nPage: uint32(cw), nPos: int32(a.scrollX)}
	si2.cbSize = uint32(unsafe.Sizeof(si2))
	pSetScrollInfo.Call(a.view, SB_HORZ, uintptr(unsafe.Pointer(&si2)), 1)
}

func (a *app) setZoom(z float64) {
	a.fitMode = 0
	a.zoom = clampF(z, 0.1, 8)
	a.relayout(true)
}

func (a *app) currentPage() int {
	if len(a.tops) == 0 {
		return 0
	}
	rc := clientRect(a.view)
	mid := a.scrollY + int(rc.Bottom)/3
	idx := 0
	for i, t := range a.tops {
		if t <= mid {
			idx = i
		}
	}
	return idx
}

func (a *app) gotoPage(i int) {
	if len(a.tops) == 0 {
		return
	}
	i = clampI(i, 0, len(a.tops)-1)
	a.scrollY = a.tops[i] - a.px(pageGap)
	a.updateScroll()
	invalidate(a.view)
	a.updateStatus()
}

func (a *app) scrollBy(dy int) {
	a.scrollY += dy
	a.updateScroll()
	invalidate(a.view)
	a.updateStatus()
}

func (a *app) updateStatus() {
	if len(a.pages) == 0 {
		return
	}
	cur := a.currentPage()
	p := a.pages[cur]
	w, h := float64(p.W)*25.4/7200, float64(p.H)*25.4/7200
	setWindowText(a.status, fmt.Sprintf(" %d / %d 쪽    용지 %.0f×%.0f mm    배율 %d%%    %s", cur+1, len(a.pages), w, h, int(math.Round(a.zoom*100)), a.path))
	if getWindowText(a.pageEdit) != fmt.Sprint(cur+1) {
		setWindowText(a.pageEdit, fmt.Sprint(cur+1))
	}
}

// ---------------------------------------------------------------- 보기 창

func (a *app) viewProc(hwnd uintptr, msg uint32, w, l uintptr) (uintptr, bool) {
	switch msg {
	case WM_SIZE:
		a.ensureBackBuffer()
		if a.fitMode != 0 {
			a.relayout(true)
		} else {
			a.updateScroll()
		}
		return 0, true
	case WM_ERASEBKGND:
		return 1, true
	case WM_PAINT:
		a.paint(hwnd)
		return 0, true
	case WM_VSCROLL:
		rc := clientRect(hwnd)
		switch int(w & 0xFFFF) {
		case SB_LINEUP:
			a.scrollBy(-a.px(40))
		case SB_LINEDOWN:
			a.scrollBy(a.px(40))
		case SB_PAGEUP:
			a.scrollBy(-int(rc.Bottom) * 9 / 10)
		case SB_PAGEDOWN:
			a.scrollBy(int(rc.Bottom) * 9 / 10)
		case SB_THUMBTRACK, SB_THUMBPOSITION:
			si := SCROLLINFO{fMask: SIF_TRACKPOS}
			si.cbSize = uint32(unsafe.Sizeof(si))
			user32.NewProc("GetScrollInfo").Call(hwnd, SB_VERT, uintptr(unsafe.Pointer(&si)))
			a.scrollY = int(si.nTrackPos)
			a.updateScroll()
			invalidate(hwnd)
			a.updateStatus()
		case SB_TOP:
			a.gotoPage(0)
		case SB_BOTTOM:
			a.gotoPage(len(a.pages) - 1)
		}
		return 0, true
	case WM_HSCROLL:
		rc := clientRect(hwnd)
		switch int(w & 0xFFFF) {
		case SB_LINEUP:
			a.scrollX -= a.px(40)
		case SB_LINEDOWN:
			a.scrollX += a.px(40)
		case SB_PAGEUP:
			a.scrollX -= int(rc.Right) * 9 / 10
		case SB_PAGEDOWN:
			a.scrollX += int(rc.Right) * 9 / 10
		case SB_THUMBTRACK, SB_THUMBPOSITION:
			si := SCROLLINFO{fMask: SIF_TRACKPOS}
			si.cbSize = uint32(unsafe.Sizeof(si))
			user32.NewProc("GetScrollInfo").Call(hwnd, SB_HORZ, uintptr(unsafe.Pointer(&si)))
			a.scrollX = int(si.nTrackPos)
		}
		a.updateScroll()
		invalidate(hwnd)
		return 0, true
	case WM_MOUSEWHEEL:
		delta := hiword(w)
		if keyDown(VK_CONTROL) {
			if delta > 0 {
				a.command(idZoomIn)
			} else {
				a.command(idZoomOut)
			}
		} else {
			a.scrollBy(-int(delta) * a.px(120) / 120)
		}
		return 0, true
	case WM_LBUTTONDOWN:
		pSetFocus.Call(hwnd)
		return 0, true
	case WM_KEYDOWN:
		rc := clientRect(hwnd)
		switch int(w) {
		case VK_DOWN:
			a.scrollBy(a.px(40))
		case VK_UP:
			a.scrollBy(-a.px(40))
		case VK_NEXT:
			a.scrollBy(int(rc.Bottom) * 9 / 10)
		case VK_PRIOR:
			a.scrollBy(-int(rc.Bottom) * 9 / 10)
		case VK_HOME:
			a.gotoPage(0)
		case VK_END:
			a.gotoPage(len(a.pages) - 1)
		case VK_LEFT:
			a.scrollX -= a.px(40)
			a.updateScroll()
			invalidate(hwnd)
		case VK_RIGHT:
			a.scrollX += a.px(40)
			a.updateScroll()
			invalidate(hwnd)
		}
		return 0, true
	}
	return 0, false
}

func (a *app) ensureBackBuffer() {
	rc := clientRect(a.view)
	w, h := maxInt(int(rc.Right), 1), maxInt(int(rc.Bottom), 1)
	if a.backDC != 0 && w == a.backW && h == a.backH {
		return
	}
	if a.backDC != 0 {
		pDeleteDC.Call(a.backDC)
		deleteObject(a.backBmp)
	}
	sdc, _, _ := pGetDC.Call(a.view)
	a.backDC, _, _ = pCreateCompatibleDC.Call(sdc)
	a.backBmp, _, _ = pCreateCompatibleBitmap.Call(sdc, uintptr(w), uintptr(h))
	selectObject(a.backDC, a.backBmp)
	pReleaseDC.Call(a.view, sdc)
	a.backW, a.backH = w, h
}

func (a *app) clearCache() {
	for k, e := range a.cache {
		deleteObject(e.hbmp)
		delete(a.cache, k)
	}
}

// pageBitmap 은 현재 배율로 그린 쪽 비트맵(캐시).
func (a *app) pageBitmap(i int, sdc uintptr) *pageCacheEntry {
	a.cacheAge++
	if e, ok := a.cache[i]; ok {
		e.age = a.cacheAge
		return e
	}
	p := a.pages[i]
	s := a.scale()
	w, h := maxInt(int(float64(p.W)*s+0.5), 1), maxInt(int(float64(p.H)*s+0.5), 1)
	// 캐시 한도: 픽셀 수 기준 (저사양 메모리 보호)
	budget := 3 * 1024 * 1024 * 4 // 약 1200만 화소
	used := 0
	for _, e := range a.cache {
		used += e.w * e.h
	}
	for used+w*h > budget && len(a.cache) > 0 {
		oldK, oldA := -1, math.MaxInt32
		for k, e := range a.cache {
			if e.age < oldA {
				oldK, oldA = k, e.age
			}
		}
		e := a.cache[oldK]
		used -= e.w * e.h
		deleteObject(e.hbmp)
		delete(a.cache, oldK)
	}
	mdc, _, _ := pCreateCompatibleDC.Call(sdc)
	bmp, _, _ := pCreateCompatibleBitmap.Call(sdc, uintptr(w), uintptr(h))
	if bmp == 0 {
		pDeleteDC.Call(mdc)
		return nil
	}
	old := selectObject(mdc, bmp)
	rc := RECT{0, 0, int32(w), int32(h)}
	pFillRect.Call(mdc, uintptr(unsafe.Pointer(&rc)), stockObject(WHITE_BRUSH))
	setupMapping(mdc, s, 0, 0)
	r := newRenderer(mdc, s, a.images, false)
	func() {
		defer func() { recover() }()
		r.drawPage(p)
	}()
	r.release()
	selectObject(mdc, old)
	pDeleteDC.Call(mdc)
	e := &pageCacheEntry{hbmp: bmp, w: w, h: h, age: a.cacheAge}
	a.cache[i] = e
	return e
}

// setupMapping 은 HWPUNIT → 장치 픽셀 변환을 설정한다. (ox, oy) 는 장치 원점.
func setupMapping(hdc uintptr, scale float64, ox, oy int) {
	pSetMapMode.Call(hdc, MM_ANISOTROPIC)
	const wext = 720000
	vext := int(math.Round(scale * wext))
	if vext < 1 {
		vext = 1
	}
	pSetWindowExtEx.Call(hdc, wext, wext, 0)
	pSetViewportExtEx.Call(hdc, uintptr(vext), uintptr(vext), 0)
	pSetViewportOrgEx.Call(hdc, uintptr(ox), uintptr(oy), 0)
}

func (a *app) paint(hwnd uintptr) {
	var ps PAINTSTRUCT
	sdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	a.ensureBackBuffer()
	bdc := a.backDC
	rc := RECT{0, 0, int32(a.backW), int32(a.backH)}
	bg, _, _ := pCreateSolidBrush.Call(0x707070)
	pFillRect.Call(bdc, uintptr(unsafe.Pointer(&rc)), bg)
	deleteObject(bg)
	shadow, _, _ := pCreateSolidBrush.Call(0x404040)
	gap := a.px(pageGap)
	for i, p := range a.pages {
		top := a.tops[i] - a.scrollY
		ph := int(float64(p.H) * a.scale())
		if top > a.backH || top+ph < 0 {
			continue
		}
		pw := int(float64(p.W) * a.scale())
		var left int
		if pw+2*gap <= a.backW {
			left = (a.backW - pw) / 2
		} else {
			left = gap - a.scrollX
		}
		src := RECT{int32(left + 3), int32(top + 3), int32(left + pw + 3), int32(top + ph + 3)}
		pFillRect.Call(bdc, uintptr(unsafe.Pointer(&src)), shadow)
		e := a.pageBitmap(i, sdc)
		if e == nil {
			continue
		}
		mdc, _, _ := pCreateCompatibleDC.Call(sdc)
		old := selectObject(mdc, e.hbmp)
		pBitBlt.Call(bdc, uintptr(left), uintptr(top), uintptr(e.w), uintptr(e.h), mdc, 0, 0, SRCCOPY)
		selectObject(mdc, old)
		pDeleteDC.Call(mdc)
	}
	deleteObject(shadow)
	if len(a.pages) == 0 {
		pSetBkMode.Call(bdc, TRANSPARENT)
		pSetTextColor.Call(bdc, 0xFFFFFF)
		selectObject(bdc, a.uiFont)
		pSetTextAlign.Call(bdc, 0)
		msg := "파일 → 열기 (Ctrl+O) 또는 HWP/HWPX 파일을 이 창에 끌어다 놓으세요."
		u := syscall.StringToUTF16(msg)
		pExtTextOutW.Call(bdc, uintptr(a.px(20)), uintptr(a.px(20)), 0, 0, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), 0)
	}
	pBitBlt.Call(sdc, 0, 0, uintptr(a.backW), uintptr(a.backH), bdc, 0, 0, SRCCOPY)
}

// ---------------------------------------------------------------- 유틸

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func clampI(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

var _ = strings.TrimSpace
