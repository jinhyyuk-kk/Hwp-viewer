package layout

import (
	"unicode/utf16"

	"hwpviewer/doc"
)

// 줄 안의 한 글자(또는 개체) 단위
type glyph struct {
	pos   int    // 텍스트 위치 (-1: 문단 머리/자동 번호 등 생성 글자)
	ch    uint16 // UTF-16 단위 (서로게이트면 hi, lo 를 n=2 로)
	lo    uint16
	n     int8 // 1 또는 2 (서로게이트 쌍)
	kind  uint8
	w     int32 // 진행 폭
	shape int
	lang  int
	ctrl  doc.Control
	objH  int32 // 개체 높이 (외부 여백 포함)
	brkOK bool  // 이 글자 뒤에서 줄을 나눌 수 있음
}

const (
	gChar = iota
	gSpace
	gTab
	gObj
	gZero // 폭 없는 제어
)

// fontFor 는 글자 모양과 언어로 그리기 글꼴과 자간 추가폭을 만든다.
func (e *engine) fontFor(shape int, lang int) (Font, int32) {
	key := shape*8 + lang
	if f, ok := e.fontCache[key]; ok {
		return f.font, f.extra
	}
	cs := e.d.CharShape(shape)
	size := cs.BaseSize * int32(cs.RelSize[lang]) / 100
	if cs.Superscript || cs.Subscript {
		size = size * 7 / 10
	}
	if size <= 0 {
		size = 1000
	}
	f := Font{Face: e.d.FaceName(lang, int(cs.FaceID[lang])), Size: size, Bold: cs.Bold, Italic: cs.Italic, Ratio: int(cs.Ratio[lang])}
	if f.Ratio <= 0 {
		f.Ratio = 100
	}
	extra := size * int32(cs.Spacing[lang]) / 100
	e.fontCache[key] = cachedFont{f, extra}
	return f, extra
}

type cachedFont struct {
	font  Font
	extra int32
}

func isBreakableCJK(r rune) bool {
	return (r >= 0xAC00 && r <= 0xD7A3) || (r >= 0x3130 && r <= 0x318F) || (r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0x3040 && r <= 0x30FF) || (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

// 줄 앞에 올 수 없는 문장부호 (금칙)
func noLineStart(r rune) bool {
	switch r {
	case '.', ',', ')', ']', '}', '!', '?', ':', ';', '%', '\'', '"', '」', '』', '〉', '》', '）', '］', '，', '．', '、', '。', '·', '~', '’', '”':
		return true
	}
	return false
}

// buildGlyphs 는 [s,e) 범위 글자들의 폭을 잰다.
func (e *engine) buildGlyphs(p *doc.Para, s, end int, out []glyph) []glyph {
	ps := e.d.ParaShape(p.ParaShape)
	text := p.Text
	if end > len(text) {
		end = len(text)
	}
	for pos := s; pos < end; pos++ {
		c := text[pos]
		if c == doc.ChFiller {
			continue
		}
		shape := p.ShapeAt(pos)
		g := glyph{pos: pos, ch: c, n: 1, shape: shape}
		switch {
		case c == doc.ChParaEnd || c == doc.ChLineBreak:
			continue
		case c == doc.ChTab:
			g.kind = gTab
			g.brkOK = true
		case c < 32 && doc.IsCtrl8(c):
			ctrl := p.Controls[pos]
			switch o := ctrl.(type) {
			case *doc.Table:
				if !o.Obj.TreatAsChar {
					continue
				}
				g.kind, g.ctrl = gObj, ctrl
				g.w = o.Obj.Width + o.Obj.OutMargin[0] + o.Obj.OutMargin[1]
				g.objH = e.objTotalHeight(ctrl)
				g.brkOK = true
			case *doc.Picture:
				if !o.Obj.TreatAsChar {
					continue
				}
				g.kind, g.ctrl = gObj, ctrl
				g.w = o.Obj.Width + o.Obj.OutMargin[0] + o.Obj.OutMargin[1]
				g.objH = e.objTotalHeight(ctrl)
				g.brkOK = true
			case *doc.Shape:
				if !o.Obj.TreatAsChar {
					continue
				}
				g.kind, g.ctrl = gObj, ctrl
				g.w = o.Obj.Width + o.Obj.OutMargin[0] + o.Obj.OutMargin[1]
				g.objH = e.objTotalHeight(ctrl)
				g.brkOK = true
			case *doc.Equation:
				g.kind, g.ctrl = gObj, ctrl
				g.w = o.Obj.Width + o.Obj.OutMargin[0] + o.Obj.OutMargin[1]
				g.objH = o.Obj.Height
			case *doc.AutoNum:
				str, ok := e.autoCache[o]
				if !ok {
					str = e.autoNumText(o)
					e.autoCache[o] = str
				}
				out = e.appendString(out, str, shape, pos)
				continue
			case *doc.Footnote:
				num, ok := e.fnNums[o]
				if !ok {
					e.footnoteSeq++
					num = e.footnoteSeq
					e.fnNums[o] = num
				}
				if e.cur != nil && !containsFn(e.cur.footnotes, o) {
					e.cur.footnotes = append(e.cur.footnotes, o)
				}
				out = e.appendString(out, FormatNumber(num, 0)+")", shape, pos)
				// 위첨자처럼 작게: 마지막 글자들 폭 축소는 그리기 단계에서
				continue
			default:
				continue
			}
		case c == doc.ChNbSpace:
			g.ch = ' '
			g.kind = gSpace
		case c == doc.ChFwSpace:
			g.ch = ' '
			g.kind = gSpace
		case c == doc.ChHyphen:
			g.ch = '-'
		case c < 32:
			continue
		case c == ' ' || c == 0x3000:
			g.kind = gSpace
			g.brkOK = true
		default:
			if c >= 0xD800 && c < 0xDC00 && pos+1 < end && text[pos+1] >= 0xDC00 && text[pos+1] < 0xE000 {
				g.lo = text[pos+1]
				g.n = 2
				pos++
			}
		}
		out = append(out, g)
	}
	// 폭 계산 (같은 글꼴끼리 묶어서)
	e.measure(out)
	// 줄 나눔 가능 위치
	for i := range out {
		g := &out[i]
		if g.kind != gChar {
			continue
		}
		r := rune(g.ch)
		if g.n == 2 {
			r = utf16.DecodeRune(rune(g.ch), rune(g.lo))
		}
		if r < 0x80 {
			if !ps.BreakLatinWord {
				g.brkOK = true
			} else if r == '-' || r == '/' {
				g.brkOK = true
			}
		} else if isBreakableCJK(r) {
			if (r >= 0xAC00 && r <= 0xD7A3) || (r >= 0x3130 && r <= 0x318F) {
				g.brkOK = !ps.BreakHangulWord
			} else {
				g.brkOK = true
			}
		} else if !ps.BreakLatinWord {
			g.brkOK = true
		}
		// 다음 글자가 줄 앞 금칙이면 여기서 나누지 않음
		if i+1 < len(out) && out[i+1].kind == gChar && noLineStart(rune(out[i+1].ch)) {
			g.brkOK = false
		}
	}
	return out
}

func (e *engine) appendString(out []glyph, s string, shape int, pos int) []glyph {
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, glyph{pos: pos, ch: u, n: 1, shape: shape, kind: gChar})
	}
	return out
}

func (e *engine) measure(gs []glyph) {
	var buf []uint16
	var adv []int32
	i := 0
	for i < len(gs) {
		g := &gs[i]
		if g.kind == gObj || g.kind == gTab || g.kind == gZero {
			i++
			continue
		}
		r := rune(g.ch)
		if g.n == 2 {
			r = utf16.DecodeRune(rune(g.ch), rune(g.lo))
		}
		lang := doc.LangOf(r)
		if g.kind == gSpace {
			lang = doc.LangHangul
			if i > 0 && gs[i-1].kind == gChar {
				lang = gs[i-1].lang
			}
		}
		f, extra := e.fontFor(g.shape, lang)
		// 같은 글꼴 연속 구간
		j := i
		buf = buf[:0]
		for j < len(gs) {
			h := &gs[j]
			if h.kind == gObj || h.kind == gTab || h.kind == gZero || h.shape != g.shape {
				break
			}
			hr := rune(h.ch)
			if h.n == 2 {
				hr = utf16.DecodeRune(rune(h.ch), rune(h.lo))
			}
			hl := doc.LangOf(hr)
			if h.kind == gSpace {
				hl = lang
			}
			if hl != lang {
				break
			}
			h.lang = lang
			buf = append(buf, h.ch)
			if h.n == 2 {
				buf = append(buf, h.lo)
			}
			j++
		}
		if cap(adv) < len(buf) {
			adv = make([]int32, len(buf))
		}
		adv = adv[:len(buf)]
		e.m.Advances(f, buf, adv)
		k := 0
		for q := i; q < j; q++ {
			h := &gs[q]
			w := adv[k]
			if h.n == 2 {
				w += adv[k+1]
				k += 2
			} else {
				k++
			}
			if h.kind == gSpace && h.ch == ' ' && gs[q].pos >= 0 && q < len(gs) {
				// 고정폭 빈칸 등은 글자 크기 절반
			}
			w = w*int32(f.Ratio)/100 + extra
			if w < 0 {
				w = 0
			}
			h.w = w
		}
		i = j
	}
}

func (e *engine) objTotalHeight(c doc.Control) int32 {
	switch o := c.(type) {
	case *doc.Table:
		h := e.tableHeight(o) + o.Obj.OutMargin[2] + o.Obj.OutMargin[3]
		if o.Caption != nil && (o.Caption.Side == 2 || o.Caption.Side == 3) {
			h += e.boxHeight(o.Caption.Paras, o.Obj.Width) + o.Caption.Gap
		}
		return h
	case *doc.Picture:
		h := o.Obj.Height + o.Obj.OutMargin[2] + o.Obj.OutMargin[3]
		if o.Caption != nil && (o.Caption.Side == 2 || o.Caption.Side == 3) {
			h += e.boxHeight(o.Caption.Paras, o.Obj.Width) + o.Caption.Gap
		}
		return h
	case *doc.Shape:
		return o.Obj.Height + o.Obj.OutMargin[2] + o.Obj.OutMargin[3]
	case *doc.Equation:
		return o.Obj.Height
	}
	return 0
}

func (e *engine) autoNumText(a *doc.AutoNum) string {
	n := 0
	switch a.Kind {
	case doc.AutoNumPage:
		n = -1 // 쪽 번호: 그릴 때 채움
	case doc.AutoNumTotalPage:
		n = -2
	case doc.AutoNumTable:
		e.tableSeq++
		n = e.tableSeq
	case doc.AutoNumPicture:
		e.picSeq++
		n = e.picSeq
	case doc.AutoNumEquation:
		e.eqSeq++
		n = e.eqSeq
	default:
		n = e.fnCurrent
		if n == 0 {
			n = e.footnoteSeq
		}
	}
	if n == -1 {
		return a.Prefix + string(rune(pageNumMarker)) + a.Suffix
	}
	if n == -2 {
		return a.Prefix + string(rune(totalPageMarker)) + a.Suffix
	}
	return a.Prefix + FormatNumber(n, a.Format) + a.Suffix
}

// 쪽 번호 자리 표시 (사용자 영역 문자). 그릴 때 실제 번호로 바뀐다.
const (
	pageNumMarker   = 0xE0F1
	totalPageMarker = 0xE0F2
)

func containsFn(l []*doc.Footnote, f *doc.Footnote) bool {
	for _, x := range l {
		if x == f {
			return true
		}
	}
	return false
}
