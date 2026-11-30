package main

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"hwpviewer/layout"
)

// 양면 방식
const (
	duplexNone   = iota
	duplexLong   // 긴 쪽 넘김 (책처럼)
	duplexShort  // 짧은 쪽 넘김 (달력처럼)
	duplexManual // 수동: 홀수 쪽 → 용지 뒤집기 → 짝수 쪽
)

type printSettings struct {
	printer   string
	devmode   []byte // 프린터 속성 (DEVMODEW + 드라이버 영역)
	rangeMode int    // 0 모두, 1 현재 쪽, 2 지정
	rangeText string
	copies    int
	collate   bool
	duplex    int
	fit       bool // 용지에 맞춤
	reverse   bool // 수동 양면: 뒷면 역순
}

func defaultPrintSettings() printSettings {
	return printSettings{copies: 1, collate: true, fit: true}
}

// ---------------------------------------------------------------- 프린터 목록

func listPrinters() []string {
	var needed, returned uint32
	flags := uintptr(PRINTER_ENUM_LOCAL | PRINTER_ENUM_CONNECTIONS)
	pEnumPrintersW.Call(flags, 0, 4, 0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if needed == 0 {
		return nil
	}
	buf := make([]byte, needed)
	r, _, _ := pEnumPrintersW.Call(flags, 0, 4, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed),
		uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if r == 0 {
		return nil
	}
	var names []string
	sz := unsafe.Sizeof(PRINTER_INFO_4{})
	for i := uint32(0); i < returned; i++ {
		pi := (*PRINTER_INFO_4)(unsafe.Pointer(&buf[uintptr(i)*sz]))
		if pi.pPrinterName != nil {
			names = append(names, utf16PtrToString(pi.pPrinterName))
		}
	}
	runtime.KeepAlive(buf)
	return names
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	var u []uint16
	for ptr := unsafe.Pointer(p); ; ptr = unsafe.Pointer(uintptr(ptr) + 2) {
		c := *(*uint16)(ptr)
		if c == 0 {
			break
		}
		u = append(u, c)
		if len(u) > 4096 {
			break
		}
	}
	return syscall.UTF16ToString(u)
}

func defaultPrinter() string {
	var n uint32 = 512
	buf := make([]uint16, n)
	r, _, _ := pGetDefaultPrinterW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// getDevMode 는 프린터의 기본 DEVMODE 를 얻는다. prompt 가 참이면 드라이버의 속성 창을 띄운다.
func getDevMode(owner uintptr, printer string, in []byte, prompt bool) ([]byte, bool) {
	var hp uintptr
	name := u16(printer)
	r, _, _ := pOpenPrinterW.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&hp)), 0)
	if r == 0 {
		return nil, false
	}
	defer pClosePrinter.Call(hp)
	size, _, _ := pDocumentPropertiesW.Call(owner, hp, uintptr(unsafe.Pointer(name)), 0, 0, 0)
	if int32(size) <= 0 {
		return nil, false
	}
	out := make([]byte, size)
	mode := uintptr(DM_OUT_BUFFER)
	var inPtr uintptr
	if len(in) > 0 {
		// 같은 프린터의 DEVMODE 만 입력으로 사용
		mode |= DM_IN_BUFFER
		buf := make([]byte, maxInt(len(in), int(size)))
		copy(buf, in)
		in = buf
		inPtr = uintptr(unsafe.Pointer(&in[0]))
	}
	if prompt {
		mode |= DM_IN_PROMPT
	}
	r, _, _ = pDocumentPropertiesW.Call(owner, hp, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&out[0])), inPtr, mode)
	runtime.KeepAlive(in)
	if int32(r) < 0 {
		return nil, false
	}
	if prompt && r != IDOK {
		return nil, false // 취소
	}
	return out, true
}

func supportsDuplex(printer string) bool {
	name := u16(printer)
	r, _, _ := pDeviceCapabilitiesW.Call(uintptr(unsafe.Pointer(name)), 0, DC_DUPLEX, 0, 0)
	return int32(r) == 1
}

func dmGet16(dm []byte, off int) int16 { return int16(binary.LittleEndian.Uint16(dm[off:])) }
func dmSet16(dm []byte, off int, v int16) {
	binary.LittleEndian.PutUint16(dm[off:], uint16(v))
}
func dmOrFields(dm []byte, f uint32) {
	binary.LittleEndian.PutUint32(dm[dmOffFields:], binary.LittleEndian.Uint32(dm[dmOffFields:])|f)
}

// ---------------------------------------------------------------- 인쇄 대화상자

const (
	cPrinter = 300 + iota
	cProps
	cAll
	cCurrent
	cRange
	cRangeText
	cCopies
	cCollate
	cDupNone
	cDupLong
	cDupShort
	cDupManual
	cFit
	cReverse
	cOK
	cCancel
	cDupInfo
)

type printDialog struct {
	a        *app
	hwnd     uintptr
	ctl      map[int]uintptr
	printers []string
	done     bool
	ok       bool
	s        printSettings
}

func (a *app) showPrintDialog() {
	d := &printDialog{a: a, ctl: map[int]uintptr{}, s: a.print}
	d.printers = listPrinters()
	if len(d.printers) == 0 {
		messageBox(a.hwnd, "설치된 프린터가 없습니다.\n[제어판 → 장치 및 프린터]에서 프린터를 추가하세요.", appTitle, MB_ICONWARNING)
		return
	}
	if d.s.printer == "" || indexOf(d.printers, d.s.printer) < 0 {
		d.s.printer = defaultPrinter()
		d.s.devmode = nil
	}
	W, H := a.px(440), a.px(470)
	var wr RECT
	pGetWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&wr)))
	x := int(wr.Left) + (int(wr.Right-wr.Left)-W)/2
	y := int(wr.Top) + (int(wr.Bottom-wr.Top)-H)/2
	d.hwnd = createWindow(WS_EX_DLGMODALFRAME, "HwpViewerDlg", "인쇄", WS_POPUP|WS_CAPTION|WS_SYSMENU,
		x, y, W, H, a.hwnd, 0, d.proc)
	d.build()
	pEnableWindow.Call(a.hwnd, 0)
	pShowWindow.Call(d.hwnd, SW_SHOW)
	pSetFocus.Call(d.ctl[cOK])
	var msg MSG
	for !d.done {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			pPostQuitMessage.Call(0)
			break
		}
		if msg.Message == WM_KEYDOWN && msg.WParam == VK_ESCAPE {
			d.done = true
			break
		}
		if msg.Message == WM_KEYDOWN && msg.WParam == VK_RETURN {
			d.collect()
			d.ok, d.done = true, true
			break
		}
		if ok, _, _ := pIsDialogMessageW.Call(d.hwnd, uintptr(unsafe.Pointer(&msg))); ok != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	pEnableWindow.Call(a.hwnd, 1)
	pDestroyWindow.Call(d.hwnd)
	pSetForegroundWindow.Call(a.hwnd)
	if d.ok {
		a.print = d.s
		a.runPrint()
	}
}

func indexOf(l []string, s string) int {
	for i, v := range l {
		if v == s {
			return i
		}
	}
	return -1
}

func (d *printDialog) build() {
	a := d.a
	px := a.px
	add := func(id int, class, text string, style uint32, x, y, w, h int) uintptr {
		hw := a.control(class, text, style, px(x), px(y), px(w), px(h), d.hwnd, id)
		if id != 0 {
			d.ctl[id] = hw
		}
		return hw
	}
	add(0, "STATIC", "프린터:", SS_LEFT, 12, 14, 60, 20)
	cb := createWindow(0, "COMBOBOX", "", WS_CHILD|WS_VISIBLE|WS_TABSTOP|WS_VSCROLL|CBS_DROPDOWNLIST, px(72), px(10), px(250), px(300), d.hwnd, cPrinter, nil)
	sendMessage(cb, WM_SETFONT, a.uiFont, 1)
	d.ctl[cPrinter] = cb
	for i, p := range d.printers {
		sendMessage(cb, CB_ADDSTRING, 0, uintptr(unsafe.Pointer(u16(p))))
		if p == d.s.printer {
			sendMessage(cb, CB_SETCURSEL, uintptr(i), 0)
		}
	}
	add(cProps, "BUTTON", "속성...", WS_TABSTOP|BS_PUSHBUTTON, 330, 9, 92, 26)

	add(0, "BUTTON", "인쇄 범위", BS_GROUPBOX, 10, 44, 412, 92)
	add(cAll, "BUTTON", fmt.Sprintf("모든 쪽 (%d쪽)", len(a.pages)), WS_TABSTOP|WS_GROUP|BS_AUTORADIOBUTTON, 22, 64, 180, 22)
	add(cCurrent, "BUTTON", fmt.Sprintf("현재 쪽 (%d쪽)", a.currentPage()+1), BS_AUTORADIOBUTTON, 220, 64, 180, 22)
	add(cRange, "BUTTON", "쪽 지정:", BS_AUTORADIOBUTTON, 22, 92, 80, 22)
	ed := createWindow(WS_EX_CLIENTEDGE, "EDIT", d.s.rangeText, WS_CHILD|WS_VISIBLE|WS_TABSTOP|ES_AUTOHSCROLL, px(104), px(92), px(150), px(22), d.hwnd, cRangeText, nil)
	sendMessage(ed, WM_SETFONT, a.uiFont, 1)
	d.ctl[cRangeText] = ed
	add(0, "STATIC", "예) 1-3, 5, 8", SS_LEFT, 262, 95, 150, 20)

	add(0, "BUTTON", "매수", BS_GROUPBOX, 10, 144, 412, 56)
	add(0, "STATIC", "인쇄 매수:", SS_LEFT, 22, 168, 70, 20)
	ce := createWindow(WS_EX_CLIENTEDGE, "EDIT", strconv.Itoa(d.s.copies), WS_CHILD|WS_VISIBLE|WS_TABSTOP|ES_NUMBER, px(94), px(165), px(50), px(22), d.hwnd, cCopies, nil)
	sendMessage(ce, WM_SETFONT, a.uiFont, 1)
	d.ctl[cCopies] = ce
	add(cCollate, "BUTTON", "한 부씩 차례대로 인쇄", WS_TABSTOP|BS_AUTOCHECKBOX, 170, 165, 230, 22)

	add(0, "BUTTON", "양면 인쇄", BS_GROUPBOX, 10, 208, 412, 156)
	add(cDupNone, "BUTTON", "단면 (한쪽 면만)", WS_TABSTOP|WS_GROUP|BS_AUTORADIOBUTTON, 22, 228, 380, 22)
	add(cDupLong, "BUTTON", "양면 - 긴 쪽으로 넘김 (일반 책 방식)", BS_AUTORADIOBUTTON, 22, 252, 380, 22)
	add(cDupShort, "BUTTON", "양면 - 짧은 쪽으로 넘김 (달력 방식)", BS_AUTORADIOBUTTON, 22, 276, 380, 22)
	add(cDupManual, "BUTTON", "수동 양면 (홀수 쪽 인쇄 → 용지 뒤집기 → 짝수 쪽)", BS_AUTORADIOBUTTON, 22, 300, 390, 22)
	add(cReverse, "BUTTON", "뒷면(짝수 쪽)을 거꾸로 인쇄", WS_TABSTOP|BS_AUTOCHECKBOX, 44, 322, 300, 20)
	add(cDupInfo, "STATIC", "", SS_LEFT, 22, 343, 390, 18)

	add(cFit, "BUTTON", "용지 크기에 맞춰 인쇄 (넘치면 축소)", WS_TABSTOP|BS_AUTOCHECKBOX, 16, 372, 400, 22)

	add(cOK, "BUTTON", "인쇄", WS_TABSTOP|BS_DEFPUSHBUTTON, 230, 404, 92, 30)
	add(cCancel, "BUTTON", "취소", WS_TABSTOP|BS_PUSHBUTTON, 330, 404, 92, 30)

	check := func(id int, on bool) {
		v := uintptr(0)
		if on {
			v = BST_CHECKED
		}
		sendMessage(d.ctl[id], BM_SETCHECK, v, 0)
	}
	check(cAll+d.s.rangeMode, true)
	check(cCollate, d.s.collate)
	check(cFit, d.s.fit)
	check(cReverse, d.s.reverse)
	check(cDupNone+d.s.duplex, true)
	d.updateDuplexInfo()
}

func (d *printDialog) checked(id int) bool {
	return sendMessage(d.ctl[id], BM_GETCHECK, 0, 0) == BST_CHECKED
}

func (d *printDialog) updateDuplexInfo() {
	ok := supportsDuplex(d.s.printer)
	pEnableWindow.Call(d.ctl[cDupLong], boolPtr(ok))
	pEnableWindow.Call(d.ctl[cDupShort], boolPtr(ok))
	if !ok && (d.checked(cDupLong) || d.checked(cDupShort)) {
		sendMessage(d.ctl[cDupLong], BM_SETCHECK, 0, 0)
		sendMessage(d.ctl[cDupShort], BM_SETCHECK, 0, 0)
		sendMessage(d.ctl[cDupManual], BM_SETCHECK, BST_CHECKED, 0)
	}
	pEnableWindow.Call(d.ctl[cReverse], boolPtr(d.checked(cDupManual)))
	if ok {
		setWindowText(d.ctl[cDupInfo], "이 프린터는 자동 양면 인쇄를 지원합니다.")
	} else {
		setWindowText(d.ctl[cDupInfo], "이 프린터는 자동 양면을 지원하지 않습니다 → 수동 양면을 쓰세요.")
	}
}

func boolPtr(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

func (d *printDialog) collect() {
	d.s.rangeMode = 0
	if d.checked(cCurrent) {
		d.s.rangeMode = 1
	} else if d.checked(cRange) {
		d.s.rangeMode = 2
	}
	d.s.rangeText = getWindowText(d.ctl[cRangeText])
	n, err := strconv.Atoi(strings.TrimSpace(getWindowText(d.ctl[cCopies])))
	if err != nil || n < 1 {
		n = 1
	}
	if n > 999 {
		n = 999
	}
	d.s.copies = n
	d.s.collate = d.checked(cCollate)
	d.s.fit = d.checked(cFit)
	d.s.reverse = d.checked(cReverse)
	for i := 0; i < 4; i++ {
		if d.checked(cDupNone + i) {
			d.s.duplex = i
		}
	}
}

func (d *printDialog) proc(hwnd uintptr, msg uint32, w, l uintptr) (uintptr, bool) {
	switch msg {
	case WM_COMMAND:
		id := int(w & 0xFFFF)
		code := (w >> 16) & 0xFFFF
		switch id {
		case cOK:
			d.collect()
			if d.s.rangeMode == 2 {
				if _, err := parseRange(d.s.rangeText, len(d.a.pages)); err != nil {
					messageBox(hwnd, err.Error(), "인쇄", MB_ICONWARNING)
					return 0, true
				}
			}
			d.ok, d.done = true, true
		case cCancel:
			d.done = true
		case cProps:
			if dm, ok := getDevMode(hwnd, d.s.printer, d.s.devmode, true); ok {
				d.s.devmode = dm
				// 드라이버 창에서 양면을 골랐으면 반영
				if len(dm) > dmOffDuplex+2 {
					switch dmGet16(dm, dmOffDuplex) {
					case DMDUP_VERTICAL:
						sendMessage(d.ctl[cDupNone+d.currentDup()], BM_SETCHECK, 0, 0)
						sendMessage(d.ctl[cDupLong], BM_SETCHECK, BST_CHECKED, 0)
					case DMDUP_HORIZONTAL:
						sendMessage(d.ctl[cDupNone+d.currentDup()], BM_SETCHECK, 0, 0)
						sendMessage(d.ctl[cDupShort], BM_SETCHECK, BST_CHECKED, 0)
					}
				}
			}
		case cPrinter:
			if code == CBN_SELCHANGE {
				i := int(sendMessage(d.ctl[cPrinter], CB_GETCURSEL, 0, 0))
				if i >= 0 && i < len(d.printers) {
					d.s.printer = d.printers[i]
					d.s.devmode = nil
					d.updateDuplexInfo()
				}
			}
		case cRangeText:
			if code == EN_CHANGE && getWindowText(d.ctl[cRangeText]) != "" {
				sendMessage(d.ctl[cAll], BM_SETCHECK, 0, 0)
				sendMessage(d.ctl[cCurrent], BM_SETCHECK, 0, 0)
				sendMessage(d.ctl[cRange], BM_SETCHECK, BST_CHECKED, 0)
			}
		case cDupNone, cDupLong, cDupShort, cDupManual:
			pEnableWindow.Call(d.ctl[cReverse], boolPtr(d.checked(cDupManual)))
		}
		return 0, true
	case WM_CLOSE:
		d.done = true
		return 0, true
	}
	return 0, false
}

func (d *printDialog) currentDup() int {
	for i := 0; i < 4; i++ {
		if d.checked(cDupNone + i) {
			return i
		}
	}
	return 0
}

// parseRange 는 "1-3, 5" 같은 쪽 범위를 0부터 시작하는 쪽 목록으로 바꾼다.
func parseRange(s string, n int) ([]int, error) {
	var out []int
	s = strings.ReplaceAll(s, "~", "-")
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if part == "" {
			continue
		}
		a, b := part, part
		if i := strings.Index(part, "-"); i >= 0 {
			a, b = part[:i], part[i+1:]
			if b == "" {
				b = strconv.Itoa(n)
			}
			if a == "" {
				a = "1"
			}
		}
		x, err1 := strconv.Atoi(strings.TrimSpace(a))
		y, err2 := strconv.Atoi(strings.TrimSpace(b))
		if err1 != nil || err2 != nil || x < 1 || y < 1 {
			return nil, fmt.Errorf("쪽 범위가 올바르지 않습니다: %q\n예) 1-3, 5, 8", part)
		}
		if x > y {
			x, y = y, x
		}
		for p := x; p <= y && p <= n; p++ {
			out = append(out, p-1)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("인쇄할 쪽이 없습니다. 쪽 범위를 확인하세요. (전체 %d쪽)", n)
	}
	return out, nil
}

// ---------------------------------------------------------------- 인쇄 작업

// 문서 용지 크기 → DEVMODE 용지 번호
func paperCode(wmm, hmm float64) int16 {
	if wmm > hmm {
		wmm, hmm = hmm, wmm
	}
	near := func(a, b float64) bool { return a > b-3 && a < b+3 }
	switch {
	case near(wmm, 210) && near(hmm, 297):
		return 9 // A4
	case near(wmm, 297) && near(hmm, 420):
		return 8 // A3
	case near(wmm, 148) && near(hmm, 210):
		return 11 // A5
	case near(wmm, 257) && near(hmm, 364):
		return 12 // B4 (JIS)
	case near(wmm, 182) && near(hmm, 257):
		return 13 // B5 (JIS)
	case near(wmm, 216) && near(hmm, 279):
		return 1 // Letter
	case near(wmm, 216) && near(hmm, 356):
		return 5 // Legal
	}
	return 0
}

type printJob struct {
	a         *app
	s         printSettings
	hdc       uintptr
	dm        []byte
	curOrient int16
	cancel    bool
	progress  uintptr
	progText  uintptr
	done      int
	total     int
	images    *imageCache
}

func (a *app) runPrint() {
	s := a.print
	var pages []int
	switch s.rangeMode {
	case 1:
		pages = []int{a.currentPage()}
	case 2:
		var err error
		pages, err = parseRange(s.rangeText, len(a.pages))
		if err != nil {
			messageBox(a.hwnd, err.Error(), "인쇄", MB_ICONWARNING)
			return
		}
	default:
		for i := range a.pages {
			pages = append(pages, i)
		}
	}
	dm := s.devmode
	if dm == nil {
		var ok bool
		dm, ok = getDevMode(a.hwnd, s.printer, nil, false)
		if !ok {
			messageBox(a.hwnd, "프린터 설정을 읽을 수 없습니다: "+s.printer, "인쇄", MB_ICONERROR)
			return
		}
	} else {
		dm = append([]byte(nil), dm...)
	}
	if len(dm) < 104 {
		messageBox(a.hwnd, "프린터 드라이버 정보가 올바르지 않습니다.", "인쇄", MB_ICONERROR)
		return
	}
	// 매수는 직접 반복 (양면 시 부 사이 빈 쪽 처리 때문)
	dmSet16(dm, dmOffCopies, 1)
	dmOrFields(dm, DM_COPIES)
	switch s.duplex {
	case duplexLong:
		dmSet16(dm, dmOffDuplex, DMDUP_VERTICAL)
		dmOrFields(dm, DM_DUPLEX)
	case duplexShort:
		dmSet16(dm, dmOffDuplex, DMDUP_HORIZONTAL)
		dmOrFields(dm, DM_DUPLEX)
	default:
		dmSet16(dm, dmOffDuplex, DMDUP_SIMPLEX)
		dmOrFields(dm, DM_DUPLEX)
	}
	job := &printJob{a: a, s: s, dm: dm, images: newImageCache(24<<20, 2600)}
	name := baseName(a.path)

	if s.duplex == duplexManual {
		front, back := manualSplit(pages, s.copies, s.reverse)
		if !job.run(name+" (앞면)", front) {
			return
		}
		if firstReal(back) < 0 {
			return
		}
		msg := "앞면 인쇄가 끝났습니다.\n\n" +
			"1. 인쇄된 종이를 꺼내 그대로 뒤집어서 용지함에 다시 넣으세요.\n" +
			"2. 준비되면 [확인]을 누르세요. 뒷면을 인쇄합니다.\n\n" +
			"(뒷면 순서가 맞지 않으면 인쇄 창에서 '뒷면을 거꾸로 인쇄'를 바꿔 보세요)"
		if messageBox(a.hwnd, msg, "수동 양면 인쇄", MB_OKCANCEL|MB_ICONINFO) != IDOK {
			return
		}
		job.run(name+" (뒷면)", back)
		return
	}
	job.run(name, job.sequence(pages, false))
}

func baseName(p string) string {
	i := strings.LastIndexAny(p, `\/`)
	return p[i+1:]
}

// manualSplit 은 수동 양면용 앞면/뒷면 순서를 만든다. 인쇄할 쪽 목록의 순서로 짝을 지으므로
// 쪽 범위가 짝수 쪽에서 시작해도 한 장의 앞뒤가 맞는다. -1 은 빈 쪽 (마지막 장 뒷면 등).
func manualSplit(pages []int, copies int, reverse bool) (front, back []int) {
	var f, b []int
	for i, p := range pages {
		if i%2 == 0 {
			f = append(f, p)
		} else {
			b = append(b, p)
		}
	}
	for len(b) < len(f) {
		b = append(b, -1)
	}
	if copies < 1 {
		copies = 1
	}
	for c := 0; c < copies; c++ {
		front = append(front, f...)
		back = append(back, b...)
	}
	if reverse {
		for i, j := 0, len(back)-1; i < j; i, j = i+1, j-1 {
			back[i], back[j] = back[j], back[i]
		}
	}
	return front, back
}

// sequence 는 매수/한 부씩/양면 빈 쪽을 반영한 실제 인쇄 순서를 만든다 (-1 = 빈 쪽).
func (j *printJob) sequence(pages []int, back bool) []int {
	s := j.s
	autoDup := s.duplex == duplexLong || s.duplex == duplexShort
	var seq []int
	if s.collate || s.copies == 1 {
		for c := 0; c < s.copies; c++ {
			seq = append(seq, pages...)
			if autoDup && len(pages)%2 == 1 && c < s.copies-1 {
				seq = append(seq, -1) // 다음 부가 새 장의 앞면에서 시작하도록
			}
		}
	} else {
		for _, p := range pages {
			for c := 0; c < s.copies; c++ {
				seq = append(seq, p)
				if autoDup {
					seq = append(seq, -1) // 같은 쪽 여러 장: 뒷면 비움
				}
			}
		}
	}
	return seq
}

func (j *printJob) run(docName string, seq []int) bool {
	if len(seq) == 0 {
		return true
	}
	a := j.a
	// 첫 쪽 방향/용지 설정
	first := firstReal(seq)
	if first >= 0 {
		j.applyPage(a.pages[first])
	}
	j.hdc, _, _ = pCreateDCW.Call(0, uintptr(unsafe.Pointer(u16(j.s.printer))), 0, uintptr(unsafe.Pointer(&j.dm[0])))
	if j.hdc == 0 {
		messageBox(a.hwnd, "프린터를 열 수 없습니다: "+j.s.printer, "인쇄", MB_ICONERROR)
		return false
	}
	defer func() {
		pDeleteDC.Call(j.hdc)
		j.images.clear()
		runtime.GC()
		debug.FreeOSMemory()
	}()
	di := DOCINFOW{lpszDocName: u16(docName)}
	di.cbSize = int32(unsafe.Sizeof(di))
	if r, _, _ := pStartDocW.Call(j.hdc, uintptr(unsafe.Pointer(&di))); int32(r) <= 0 {
		messageBox(a.hwnd, "인쇄를 시작할 수 없습니다.", "인쇄", MB_ICONERROR)
		return false
	}
	j.showProgress(len(seq))
	defer j.closeProgress()
	for i, pi := range seq {
		if j.cancel {
			pAbortDoc.Call(j.hdc)
			return false
		}
		j.setProgress(i+1, len(seq))
		if pi >= 0 {
			p := a.pages[pi]
			if j.applyPage(p) {
				pResetDCW.Call(j.hdc, uintptr(unsafe.Pointer(&j.dm[0])))
			}
		}
		if r, _, _ := pStartPage.Call(j.hdc); int32(r) <= 0 {
			pAbortDoc.Call(j.hdc)
			messageBox(a.hwnd, "인쇄 중 오류가 발생했습니다.", "인쇄", MB_ICONERROR)
			return false
		}
		if pi >= 0 {
			j.drawPage(a.pages[pi])
		}
		if r, _, _ := pEndPage.Call(j.hdc); int32(r) <= 0 {
			pAbortDoc.Call(j.hdc)
			messageBox(a.hwnd, "인쇄 중 오류가 발생했습니다.", "인쇄", MB_ICONERROR)
			return false
		}
		// 그림 메모리는 쪽마다 비움 (저사양)
		j.images.clear()
	}
	pEndDoc.Call(j.hdc)
	return true
}

func firstReal(seq []int) int {
	for _, p := range seq {
		if p >= 0 {
			return p
		}
	}
	return -1
}

// applyPage 는 쪽 방향/용지를 DEVMODE 에 넣는다. 바뀌었으면 true.
func (j *printJob) applyPage(p *layout.Page) bool {
	orient := int16(DMORIENT_PORTRAIT)
	if p.W > p.H {
		orient = DMORIENT_LANDSCAPE
	}
	changed := false
	if dmGet16(j.dm, dmOffOrientation) != orient {
		dmSet16(j.dm, dmOffOrientation, orient)
		dmOrFields(j.dm, DM_ORIENTATION)
		changed = true
	}
	wmm, hmm := float64(p.W)*25.4/7200, float64(p.H)*25.4/7200
	if code := paperCode(wmm, hmm); code != 0 && dmGet16(j.dm, dmOffPaperSize) != code {
		dmSet16(j.dm, dmOffPaperSize, code)
		dmOrFields(j.dm, DM_PAPERSIZE)
		changed = true
	}
	return changed
}

func (j *printJob) drawPage(p *layout.Page) {
	hdc := j.hdc
	dpiX := float64(deviceCaps(hdc, LOGPIXELSX))
	dpiY := float64(deviceCaps(hdc, LOGPIXELSY))
	physW := float64(deviceCaps(hdc, PHYSICALWIDTH))
	physH := float64(deviceCaps(hdc, PHYSICALHEIGHT))
	offX := float64(deviceCaps(hdc, PHYSICALOFFSETX))
	offY := float64(deviceCaps(hdc, PHYSICALOFFSETY))
	if dpiX <= 0 {
		dpiX = 600
	}
	if dpiY <= 0 {
		dpiY = dpiX
	}
	sx := dpiX / 7200
	sy := dpiY / 7200
	pageW := float64(p.W) * sx
	pageH := float64(p.H) * sy
	ox, oy := -offX, -offY
	if j.s.fit && physW > 0 && physH > 0 {
		f := 1.0
		if pageW > physW+1 || pageH > physH+1 {
			f = minF(physW/pageW, physH/pageH)
		}
		sx *= f
		sy *= f
		ox += (physW - pageW*f) / 2
		oy += (physH - pageH*f) / 2
		if f == 1 {
			// 용지와 같으면 원래 위치
			ox, oy = -offX+(physW-pageW)/2, -offY+(physH-pageH)/2
			if pageW >= physW-2 {
				ox = -offX
			}
			if pageH >= physH-2 {
				oy = -offY
			}
		}
	}
	pSaveDC.Call(hdc)
	pSetMapMode.Call(hdc, MM_ANISOTROPIC)
	const wext = 720000
	pSetWindowExtEx.Call(hdc, wext, wext, 0)
	pSetViewportExtEx.Call(hdc, uintptr(int(sx*wext+0.5)), uintptr(int(sy*wext+0.5)), 0)
	pSetViewportOrgEx.Call(hdc, uintptr(int(ox)), uintptr(int(oy)), 0)
	r := newRenderer(hdc, sx, j.images, true)
	func() {
		defer func() { recover() }()
		r.drawPage(p)
	}()
	r.release()
	pRestoreDC.Call(hdc, ^uintptr(0))
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// ---------------------------------------------------------------- 진행 창

func (j *printJob) showProgress(total int) {
	a := j.a
	W, H := a.px(320), a.px(130)
	var wr RECT
	pGetWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&wr)))
	x := int(wr.Left) + (int(wr.Right-wr.Left)-W)/2
	y := int(wr.Top) + (int(wr.Bottom-wr.Top)-H)/2
	j.progress = createWindow(WS_EX_DLGMODALFRAME, "HwpViewerDlg", "인쇄 중", WS_POPUP|WS_CAPTION, x, y, W, H, a.hwnd, 0,
		func(hwnd uintptr, msg uint32, w, l uintptr) (uintptr, bool) {
			if msg == WM_COMMAND && int(w&0xFFFF) == cCancel {
				j.cancel = true
				return 0, true
			}
			if msg == WM_CLOSE {
				j.cancel = true
				return 0, true
			}
			return 0, false
		})
	j.progText = a.control("STATIC", "준비 중...", SS_LEFT, a.px(16), a.px(16), a.px(290), a.px(22), j.progress, 0)
	a.control("BUTTON", "취소", WS_TABSTOP|BS_PUSHBUTTON, a.px(110), a.px(56), a.px(92), a.px(28), j.progress, cCancel)
	pEnableWindow.Call(a.hwnd, 0)
	pShowWindow.Call(j.progress, SW_SHOW)
	pUpdateWindow.Call(j.progress)
}

func (j *printJob) setProgress(i, total int) {
	setWindowText(j.progText, fmt.Sprintf("%d / %d 쪽 보내는 중...", i, total))
	// 메시지 처리 (취소 버튼, 화면 갱신)
	var msg MSG
	for {
		r, _, _ := pPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, PM_REMOVE)
		if r == 0 {
			break
		}
		if msg.Message == WM_QUIT {
			j.cancel = true
			pPostQuitMessage.Call(msg.WParam)
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (j *printJob) closeProgress() {
	pEnableWindow.Call(j.a.hwnd, 1)
	if j.progress != 0 {
		pDestroyWindow.Call(j.progress)
		j.progress = 0
	}
	pSetForegroundWindow.Call(j.a.hwnd)
}
