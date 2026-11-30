package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"syscall"
	"unsafe"

	"hwpviewer/doc"
	"hwpviewer/layout"
)

// ---------------------------------------------------------------- 글꼴 찾기

var (
	installedFonts map[string]bool
	koreanFonts    []string // 한글 문자 집합을 지원하는 글꼴 (최후 대체용)
	enumKorean     bool
	resolvedFaces  = map[string]string{}
	enumCallback   uintptr
)

func enumFontsProc(lf *LOGFONTW, tm uintptr, ftype uintptr, lparam uintptr) uintptr {
	name := syscall.UTF16ToString(lf.lfFaceName[:])
	if name != "" && name[0] != '@' {
		if enumKorean {
			koreanFonts = append(koreanFonts, name)
		} else {
			installedFonts[strings.ToLower(name)] = true
		}
	}
	return 1
}

func loadInstalledFonts() {
	installedFonts = map[string]bool{}
	hdc, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, hdc)
	if enumCallback == 0 {
		enumCallback = syscall.NewCallback(enumFontsProc)
	}
	lf := LOGFONTW{lfCharSet: DEFAULT_CHARSET}
	pEnumFontFamiliesExW.Call(hdc, uintptr(unsafe.Pointer(&lf)), enumCallback, 0, 0)
	enumKorean = true
	lf = LOGFONTW{lfCharSet: HANGUL_CHARSET}
	pEnumFontFamiliesExW.Call(hdc, uintptr(unsafe.Pointer(&lf)), enumCallback, 0, 0)
	enumKorean = false
}

var serifFallback = []string{"함초롬바탕", "바탕", "Batang", "바탕체", "BatangChe", "나눔명조", "NanumMyeongjo", "궁서", "Gungsuh",
	"Noto Serif KR", "Noto Serif CJK KR", "UnBatang"}
var sansFallback = []string{"함초롬돋움", "맑은 고딕", "Malgun Gothic", "돋움", "Dotum", "굴림", "Gulim", "나눔고딕", "NanumGothic",
	"Noto Sans KR", "Noto Sans CJK KR", "UnDotum", "Arial Unicode MS"}

// 자주 쓰는 한글 글꼴의 영문 이름
var faceAlias = map[string][]string{
	"바탕": {"Batang"}, "바탕체": {"BatangChe"}, "돋움": {"Dotum"}, "돋움체": {"DotumChe"},
	"굴림": {"Gulim"}, "굴림체": {"GulimChe"}, "궁서": {"Gungsuh"}, "궁서체": {"GungsuhChe"},
	"맑은 고딕": {"Malgun Gothic"}, "나눔고딕": {"NanumGothic"}, "나눔명조": {"NanumMyeongjo"},
	"함초롬바탕": {"HCR Batang"}, "함초롬돋움": {"HCR Dotum"},
}

func fontInstalled(name string) bool { return installedFonts[strings.ToLower(name)] }

// resolveFace 는 설치되지 않은 글꼴을 비슷한 설치 글꼴로 바꾼다.
func resolveFace(name string) string {
	if r, ok := resolvedFaces[name]; ok {
		return r
	}
	res := ""
	if name != "" && fontInstalled(name) {
		res = name
	}
	if res == "" {
		for _, a := range faceAlias[name] {
			if fontInstalled(a) {
				res = a
				break
			}
		}
	}
	if res == "" {
		list := sansFallback
		if layout.IsSerifFace(name) {
			list = serifFallback
		}
		for _, f := range list {
			if fontInstalled(f) {
				res = f
				break
			}
		}
	}
	if res == "" && len(koreanFonts) > 0 {
		res = koreanFonts[0]
	}
	if res == "" {
		res = name
	}
	resolvedFaces[name] = res
	return res
}

func makeLogFont(face string, height, width int32, bold, italic bool) LOGFONTW {
	lf := LOGFONTW{lfHeight: -height, lfWidth: width, lfWeight: FW_NORMAL, lfCharSet: DEFAULT_CHARSET,
		lfOutPrecision: OUT_TT_PRECIS, lfQuality: PROOF_QUALITY}
	if bold {
		lf.lfWeight = FW_BOLD
	}
	if italic {
		lf.lfItalic = 1
	}
	u, _ := syscall.UTF16FromString(face)
	if len(u) > 31 {
		u = u[:31]
		u = append(u, 0)
	}
	copy(lf.lfFaceName[:], u)
	return lf
}

func createFont(lf *LOGFONTW) uintptr {
	h, _, _ := pCreateFontIndirectW.Call(uintptr(unsafe.Pointer(lf)))
	return h
}

// ---------------------------------------------------------------- 측정기

const refSize = 2048

type fontKey struct {
	face         string
	bold, italic bool
}

type measFont struct {
	hfont  uintptr
	blocks map[uint16]*[256]int32
}

type gdiMeasurer struct {
	hdc   uintptr
	fonts map[fontKey]*measFont
}

func newMeasurer() *gdiMeasurer {
	hdc, _, _ := pCreateCompatibleDC.Call(0)
	pSetMapMode.Call(hdc, MM_TEXT)
	return &gdiMeasurer{hdc: hdc, fonts: map[fontKey]*measFont{}}
}

func (m *gdiMeasurer) font(f layout.Font) *measFont {
	k := fontKey{resolveFace(f.Face), f.Bold, f.Italic}
	mf := m.fonts[k]
	if mf == nil {
		lf := makeLogFont(k.face, refSize, 0, f.Bold, f.Italic)
		mf = &measFont{hfont: createFont(&lf), blocks: map[uint16]*[256]int32{}}
		m.fonts[k] = mf
	}
	return mf
}

func (m *gdiMeasurer) Advances(f layout.Font, s []uint16, out []int32) {
	mf := m.font(f)
	selected := false
	sel := func() {
		if !selected {
			selectObject(m.hdc, mf.hfont)
			selected = true
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0xD800 && c < 0xDC00 && i+1 < len(s) {
			sel()
			var sz [2]int32
			pGetTextExtentPoint32W.Call(m.hdc, uintptr(unsafe.Pointer(&s[i])), 2, uintptr(unsafe.Pointer(&sz[0])))
			out[i] = int32(int64(sz[0]) * int64(f.Size) / refSize)
			out[i+1] = 0
			i++
			continue
		}
		blk := mf.blocks[c>>8]
		if blk == nil {
			sel()
			blk = &[256]int32{}
			base := uintptr(c &^ 0xFF)
			r, _, _ := pGetCharWidth32W.Call(m.hdc, base, base+255, uintptr(unsafe.Pointer(&blk[0])))
			if r == 0 {
				for k := range blk {
					blk[k] = refSize / 2
				}
			}
			mf.blocks[c>>8] = blk
		}
		out[i] = int32(int64(blk[c&0xFF]) * int64(f.Size) / refSize)
	}
}

// ---------------------------------------------------------------- 그리기

type rfKey struct {
	face         string
	size         int32
	bold, italic bool
	ratio        int
}

type penKey struct {
	style int
	width int32
	color doc.Color
}

type renderer struct {
	hdc     uintptr
	scale   float64 // 장치 픽셀 / HWPUNIT
	fonts   map[rfKey]uintptr
	pens    map[penKey]uintptr
	brushes map[doc.Color]uintptr
	images  *imageCache
	print   bool
}

func newRenderer(hdc uintptr, scale float64, ic *imageCache, print bool) *renderer {
	return &renderer{hdc: hdc, scale: scale, fonts: map[rfKey]uintptr{}, pens: map[penKey]uintptr{},
		brushes: map[doc.Color]uintptr{}, images: ic, print: print}
}

func (r *renderer) release() {
	selectObject(r.hdc, stockObject(NULL_PEN))
	selectObject(r.hdc, stockObject(NULL_BRUSH))
	selectObject(r.hdc, stockObject(DEFAULT_GUI_FONT))
	for _, h := range r.fonts {
		deleteObject(h)
	}
	for _, h := range r.pens {
		deleteObject(h)
	}
	for _, h := range r.brushes {
		deleteObject(h)
	}
	r.fonts, r.pens, r.brushes = nil, nil, nil
}

func (r *renderer) font(f layout.Font) uintptr {
	k := rfKey{resolveFace(f.Face), f.Size, f.Bold, f.Italic, f.Ratio}
	if h, ok := r.fonts[k]; ok {
		return h
	}
	lf := makeLogFont(k.face, f.Size, 0, f.Bold, f.Italic)
	if f.Ratio != 100 && f.Ratio > 0 {
		// 장평: 기본 글꼴의 평균 폭에 비율 적용
		h0 := createFont(&lf)
		old := selectObject(r.hdc, h0)
		var tm TEXTMETRICW
		pGetTextMetricsW.Call(r.hdc, uintptr(unsafe.Pointer(&tm)))
		selectObject(r.hdc, old)
		deleteObject(h0)
		if tm.tmAveCharWidth > 0 {
			lf.lfWidth = tm.tmAveCharWidth * int32(f.Ratio) / 100
			if lf.lfWidth < 1 {
				lf.lfWidth = 1
			}
		}
	}
	h := createFont(&lf)
	r.fonts[k] = h
	return h
}

func (r *renderer) brush(c doc.Color) uintptr {
	if h, ok := r.brushes[c]; ok {
		return h
	}
	h, _, _ := pCreateSolidBrush.Call(uintptr(c & 0xFFFFFF))
	r.brushes[c] = h
	return h
}

func (r *renderer) pen(style int, width int32, c doc.Color) uintptr {
	k := penKey{style, width, c}
	if h, ok := r.pens[k]; ok {
		return h
	}
	ps := PS_SOLID
	switch style {
	case 2, 6:
		ps = PS_DASH
	case 3, 7:
		ps = PS_DOT
	case 4:
		ps = PS_DASHDOT
	case 5:
		ps = PS_DASHDOTDOT
	}
	var h uintptr
	devW := float64(width) * r.scale
	if devW < 1.5 {
		// 얇은 선: 장치 1픽셀 선
		h, _, _ = pCreatePen.Call(uintptr(ps), 0, uintptr(c&0xFFFFFF))
	} else {
		lb := LOGBRUSH{lbStyle: BS_SOLID, lbColor: uint32(c & 0xFFFFFF)}
		h, _, _ = pExtCreatePen.Call(uintptr(PS_GEOMETRIC|ps|PS_ENDCAP_FLAT|PS_JOIN_MITER), uintptr(width), uintptr(unsafe.Pointer(&lb)), 0, 0)
	}
	r.pens[k] = h
	return h
}

// drawPage 는 쪽의 그리기 목록을 현재 DC 좌표계(HWPUNIT)로 그린다.
func (r *renderer) drawPage(p *layout.Page) {
	hdc := r.hdc
	pSetBkMode.Call(hdc, TRANSPARENT)
	pSetTextAlign.Call(hdc, TA_BASELINE|TA_LEFT)
	var dxBuf []int32
	for _, it := range p.Items {
		switch t := it.(type) {
		case *layout.Rect:
			if t.Fill.IsNone() || t.W <= 0 || t.H <= 0 {
				continue
			}
			rc := RECT{t.X, t.Y, t.X + t.W, t.Y + t.H}
			pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), r.brush(t.Fill))
		case *layout.Text:
			if len(t.Text) == 0 {
				continue
			}
			selectObject(hdc, r.font(t.Font))
			pSetTextColor.Call(hdc, uintptr(t.Color&0xFFFFFF))
			if cap(dxBuf) < len(t.Dx) {
				dxBuf = make([]int32, len(t.Dx))
			}
			dxBuf = dxBuf[:len(t.Dx)]
			copy(dxBuf, t.Dx)
			// 서로게이트 쌍: GDI 는 첫 단위에 진행폭
			for i := 0; i+1 < len(t.Text); i++ {
				if t.Text[i] >= 0xD800 && t.Text[i] < 0xDC00 {
					dxBuf[i], dxBuf[i+1] = dxBuf[i]+dxBuf[i+1], 0
					i++
				}
			}
			pExtTextOutW.Call(hdc, uintptr(t.X), uintptr(t.Y), 0, 0,
				uintptr(unsafe.Pointer(&t.Text[0])), uintptr(len(t.Text)), uintptr(unsafe.Pointer(&dxBuf[0])))
		case *layout.Line:
			if t.Style == 0 {
				continue
			}
			w := t.Width
			if w < 1 {
				w = 1
			}
			selectObject(hdc, r.pen(t.Style, w, t.Color))
			pMoveToEx.Call(hdc, uintptr(t.X1), uintptr(t.Y1), 0)
			pLineTo.Call(hdc, uintptr(t.X2), uintptr(t.Y2))
		case *layout.Poly:
			if len(t.Pts) < 2 {
				continue
			}
			r.selectPenBrush(t.Line, t.Fill)
			pts := make([]POINT, len(t.Pts))
			for i, p := range t.Pts {
				pts[i] = POINT{p[0], p[1]}
			}
			if t.Closed {
				pPolygon.Call(hdc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
			} else if t.Line.Visible() {
				pPolyline.Call(hdc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
			}
		case *layout.Ellipse:
			r.selectPenBrush(t.Line, t.Fill)
			pEllipse.Call(hdc, uintptr(t.X), uintptr(t.Y), uintptr(t.X+t.W), uintptr(t.Y+t.H))
		case *layout.Image:
			if r.images != nil {
				r.images.draw(r, t)
			}
		}
	}
}

func (r *renderer) selectPenBrush(l doc.BorderLine, fill doc.Color) {
	if l.Visible() {
		w := l.Width
		if w < 1 {
			w = 1
		}
		selectObject(r.hdc, r.pen(l.Type, w, l.Color))
	} else {
		selectObject(r.hdc, stockObject(NULL_PEN))
	}
	if fill.IsNone() {
		selectObject(r.hdc, stockObject(NULL_BRUSH))
	} else {
		selectObject(r.hdc, r.brush(fill))
	}
}

// ---------------------------------------------------------------- 그림

type dib struct {
	w, h int
	info BITMAPINFOHEADER
	bits []byte // BGRA 아래→위
	// BMP 원본을 그대로 쓸 때
	rawInfo []byte
	rawBits []byte
	// 메타파일
	emf   []byte
	isWMF bool
	wmfX  int32
	wmfY  int32
	bytes int
}

type imageCache struct {
	entries map[*doc.BinData]*dib
	order   []*doc.BinData
	total   int
	limit   int
	maxDim  int // 디코딩 후 최대 변 길이
}

func newImageCache(limitBytes int, maxDim int) *imageCache {
	return &imageCache{entries: map[*doc.BinData]*dib{}, limit: limitBytes, maxDim: maxDim}
}

func (c *imageCache) clear() {
	c.entries = map[*doc.BinData]*dib{}
	c.order = nil
	c.total = 0
}

func (c *imageCache) get(b *doc.BinData) *dib {
	if d, ok := c.entries[b]; ok {
		return d
	}
	d := decodeImage(b, c.maxDim)
	if d == nil {
		d = &dib{}
	}
	c.entries[b] = d
	c.order = append(c.order, b)
	c.total += d.bytes
	for c.total > c.limit && len(c.order) > 1 {
		old := c.order[0]
		c.order = c.order[1:]
		if od := c.entries[old]; od != nil {
			c.total -= od.bytes
		}
		delete(c.entries, old)
	}
	return d
}

func (c *imageCache) draw(r *renderer, im *layout.Image) {
	d := c.get(im.Data)
	if d == nil {
		return
	}
	hdc := r.hdc
	if d.emf != nil {
		var h uintptr
		if d.isWMF {
			mp := METAFILEPICT{mm: MM_ANISOTROPIC, xExt: d.wmfX, yExt: d.wmfY}
			h, _, _ = pSetWinMetaFileBits.Call(uintptr(len(d.emf)), uintptr(unsafe.Pointer(&d.emf[0])), 0, uintptr(unsafe.Pointer(&mp)))
		} else {
			h, _, _ = pSetEnhMetaFileBits.Call(uintptr(len(d.emf)), uintptr(unsafe.Pointer(&d.emf[0])))
		}
		if h != 0 {
			pSaveDC.Call(hdc)
			rc := RECT{im.X, im.Y, im.X + im.W, im.Y + im.H}
			pPlayEnhMetaFile.Call(hdc, h, uintptr(unsafe.Pointer(&rc)))
			pDeleteEnhMetaFile.Call(h)
			pRestoreDC.Call(hdc, ^uintptr(0)) // -1
		}
		return
	}
	if d.w <= 0 || d.h <= 0 {
		return
	}
	sx := int(im.Crop[0] * float64(d.w))
	sy := int(im.Crop[1] * float64(d.h))
	sw := int((im.Crop[2]-im.Crop[0])*float64(d.w) + 0.5)
	sh := int((im.Crop[3]-im.Crop[1])*float64(d.h) + 0.5)
	if sw <= 0 || sh <= 0 {
		sx, sy, sw, sh = 0, 0, d.w, d.h
	}
	// 아래→위 DIB 의 원본 y 는 아래 기준
	srcY := d.h - sy - sh
	pSetStretchBltMode.Call(hdc, HALFTONE)
	pSetBrushOrgEx.Call(hdc, 0, 0, 0)
	if d.rawInfo != nil {
		pStretchDIBits.Call(hdc, uintptr(im.X), uintptr(im.Y), uintptr(im.W), uintptr(im.H),
			uintptr(sx), uintptr(srcY), uintptr(sw), uintptr(sh),
			uintptr(unsafe.Pointer(&d.rawBits[0])), uintptr(unsafe.Pointer(&d.rawInfo[0])), DIB_RGB_COLORS, SRCCOPY)
		return
	}
	pStretchDIBits.Call(hdc, uintptr(im.X), uintptr(im.Y), uintptr(im.W), uintptr(im.H),
		uintptr(sx), uintptr(srcY), uintptr(sw), uintptr(sh),
		uintptr(unsafe.Pointer(&d.bits[0])), uintptr(unsafe.Pointer(&d.info)), DIB_RGB_COLORS, SRCCOPY)
}

func decodeImage(b *doc.BinData, maxDim int) *dib {
	data := b.Data
	if len(data) < 16 {
		return nil
	}
	// BMP: 그대로 사용
	if data[0] == 'B' && data[1] == 'M' && len(data) > 54 {
		off := binary.LittleEndian.Uint32(data[10:])
		hs := binary.LittleEndian.Uint32(data[14:])
		if int(off) < len(data) && hs >= 12 && int(14+hs) <= len(data) && hs >= 40 {
			w := int32(binary.LittleEndian.Uint32(data[18:]))
			h := int32(binary.LittleEndian.Uint32(data[22:]))
			if h < 0 {
				h = -h
			}
			info := make([]byte, int(off)-14)
			copy(info, data[14:off])
			bits := data[off:]
			return &dib{w: int(w), h: int(h), rawInfo: info, rawBits: bits, bytes: len(data)}
		}
	}
	// WMF (placeable)
	if binary.LittleEndian.Uint32(data) == 0x9AC6CDD7 && len(data) > 22 {
		l := int16(binary.LittleEndian.Uint16(data[6:]))
		t := int16(binary.LittleEndian.Uint16(data[8:]))
		rr := int16(binary.LittleEndian.Uint16(data[10:]))
		bb := int16(binary.LittleEndian.Uint16(data[12:]))
		inch := int32(binary.LittleEndian.Uint16(data[14:]))
		if inch == 0 {
			inch = 1440
		}
		return &dib{emf: data[22:], isWMF: true, wmfX: (int32(rr) - int32(l)) * 2540 / inch, wmfY: (int32(bb) - int32(t)) * 2540 / inch, bytes: len(data)}
	}
	if len(data) > 44 && binary.LittleEndian.Uint32(data) == 1 && string(data[40:44]) == " EMF" {
		return &dib{emf: data, bytes: len(data)}
	}
	if b.Ext == "wmf" && len(data) > 18 {
		return &dib{emf: data, isWMF: true, wmfX: 0, wmfY: 0, bytes: len(data)}
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return toDIB(img, maxDim)
}

// toDIB 는 그림을 흰 바탕에 합성한 32비트 아래→위 DIB 로 바꾼다 (필요하면 축소).
func toDIB(img image.Image, maxDim int) *dib {
	bd := img.Bounds()
	sw, sh := bd.Dx(), bd.Dy()
	if sw <= 0 || sh <= 0 {
		return nil
	}
	dw, dh := sw, sh
	if maxDim > 0 && (sw > maxDim || sh > maxDim) {
		if sw >= sh {
			dw = maxDim
			dh = sh * maxDim / sw
		} else {
			dh = maxDim
			dw = sw * maxDim / sh
		}
		if dw < 1 {
			dw = 1
		}
		if dh < 1 {
			dh = 1
		}
	}
	bits := make([]byte, dw*dh*4)
	for y := 0; y < dh; y++ {
		syy := bd.Min.Y + y*sh/dh
		row := bits[(dh-1-y)*dw*4:]
		for x := 0; x < dw; x++ {
			sxx := bd.Min.X + x*sw/dw
			r, g, b, a := pixel(img, sxx, syy)
			if a < 0xFFFF {
				// 흰 바탕 합성 (값은 미리 곱해진 알파)
				inv := 0xFFFF - a
				r += inv
				g += inv
				b += inv
			}
			o := x * 4
			row[o] = byte(b >> 8)
			row[o+1] = byte(g >> 8)
			row[o+2] = byte(r >> 8)
			row[o+3] = 0
		}
	}
	d := &dib{w: dw, h: dh, bits: bits, bytes: len(bits)}
	d.info = BITMAPINFOHEADER{biSize: 40, biWidth: int32(dw), biHeight: int32(dh), biPlanes: 1, biBitCount: 32}
	return d
}

func pixel(img image.Image, x, y int) (r, g, b, a uint32) {
	switch m := img.(type) {
	case *image.YCbCr:
		yi := m.YOffset(x, y)
		ci := m.COffset(x, y)
		c := color.YCbCr{Y: m.Y[yi], Cb: m.Cb[ci], Cr: m.Cr[ci]}
		r, g, b, _ = c.RGBA()
		return r, g, b, 0xFFFF
	case *image.RGBA:
		i := m.PixOffset(x, y)
		p := m.Pix[i : i+4]
		return uint32(p[0]) * 0x101, uint32(p[1]) * 0x101, uint32(p[2]) * 0x101, uint32(p[3]) * 0x101
	case *image.NRGBA:
		i := m.PixOffset(x, y)
		p := m.Pix[i : i+4]
		a := uint32(p[3]) * 0x101
		return uint32(p[0]) * a / 0xFF, uint32(p[1]) * a / 0xFF, uint32(p[2]) * a / 0xFF, a
	}
	return img.At(x, y).RGBA()
}
