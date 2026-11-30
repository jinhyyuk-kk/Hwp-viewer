// Package hwpx 는 HWPX(OWPML, zip+xml) 문서를 읽는다.
package hwpx

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"hwpviewer/doc"
)

type parser struct {
	zr       *zip.Reader
	files    map[string]*zip.File
	doc      *doc.Document
	manifest map[string]string // item id → href
	// HWPX 의 ID 는 명시적이므로 ID → 인덱스 매핑
	charIdx map[int]int
	paraIdx map[int]int
}

func Parse(b []byte) (*doc.Document, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("HWPX(zip) 열기 실패: %v", err)
	}
	p := &parser{zr: zr, files: map[string]*zip.File{}, manifest: map[string]string{},
		doc: &doc.Document{Bin: map[string]*doc.BinData{}}, charIdx: map[int]int{}, paraIdx: map[int]int{}}
	for _, f := range zr.File {
		p.files[strings.TrimPrefix(f.Name, "/")] = f
	}
	if _, ok := p.files["Contents/header.xml"]; !ok {
		return nil, errors.New("HWPX 문서가 아닙니다 (Contents/header.xml 없음)")
	}
	// 매니페스트
	var sections []string
	if hpf, err := p.read("Contents/content.hpf"); err == nil {
		if root, err := parseXML(hpf); err == nil {
			for _, it := range root.all("item", nil) {
				id, href := it.attr("id"), it.attr("href")
				if id != "" && href != "" {
					p.manifest[id] = href
				}
			}
			for _, ir := range root.all("itemref", nil) {
				href := p.manifest[ir.attr("idref")]
				if strings.Contains(strings.ToLower(href), "section") {
					sections = append(sections, href)
				}
			}
		}
	}
	if len(sections) == 0 {
		for name := range p.files {
			l := strings.ToLower(name)
			if strings.HasPrefix(l, "contents/section") && strings.HasSuffix(l, ".xml") {
				sections = append(sections, name)
			}
		}
		sort.Slice(sections, func(i, j int) bool { return secNum(sections[i]) < secNum(sections[j]) })
	}
	hb, err := p.read("Contents/header.xml")
	if err != nil {
		return nil, err
	}
	hroot, err := parseXML(hb)
	if err != nil {
		return nil, fmt.Errorf("header.xml 해석 실패: %v", err)
	}
	p.parseHeader(hroot)
	hroot = nil
	for _, s := range sections {
		name := s
		if _, ok := p.files[name]; !ok {
			name = "Contents/" + path.Base(s)
		}
		sb, err := p.read(name)
		if err != nil {
			p.doc.Warnings = append(p.doc.Warnings, err.Error())
			continue
		}
		root, err := parseXML(sb)
		if err != nil {
			p.doc.Warnings = append(p.doc.Warnings, name+": "+err.Error())
			continue
		}
		sec := root.find("sec")
		if sec == nil {
			continue
		}
		p.doc.Sections = append(p.doc.Sections, p.parseSection(sec))
	}
	if len(p.doc.Sections) == 0 {
		return nil, errors.New("본문 구역을 찾을 수 없습니다")
	}
	return p.doc, nil
}

func secNum(s string) int {
	b := path.Base(s)
	b = strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(b), "section"), ".xml")
	n, _ := strconv.Atoi(b)
	return n
}

func (p *parser) read(name string) ([]byte, error) {
	f, ok := p.files[name]
	if !ok {
		for n, ff := range p.files {
			if strings.EqualFold(n, name) {
				f, ok = ff, true
				break
			}
		}
		if !ok {
			return nil, fmt.Errorf("파일 없음: %s", name)
		}
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, 512<<20))
}

// ------------------------------------------------------------- 값 변환

func parseColor(s string) doc.Color {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "none") {
		return doc.NoColor
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 8 { // AARRGGBB
		a, _ := strconv.ParseUint(s[:2], 16, 8)
		s = s[2:]
		if a == 0xFF {
			return doc.NoColor
		}
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil || len(s) != 6 {
		return doc.NoColor
	}
	r, g, b := (v>>16)&0xFF, (v>>8)&0xFF, v&0xFF
	return doc.Color(r | g<<8 | b<<16)
}

var borderTypes = map[string]int{
	"NONE": 0, "SOLID": 1, "DASH": 2, "DOT": 3, "DASH_DOT": 4, "DASH_DOT_DOT": 5,
	"LONG_DASH": 6, "CIRCLE": 7, "DOUBLE_SLIM": 8, "SLIM_THICK": 9, "THICK_SLIM": 10,
	"SLIM_THICK_SLIM": 11, "WAVE": 12, "DOUBLE_WAVE": 13, "THICK_3D": 14, "THICK_3D_REVERS": 15,
	"3D": 16, "3D_REVERS": 17,
}

// parseWidth 는 "0.12 mm" 같은 굵기 문자열 → HWPUNIT
func parseWidth(s string) int32 {
	s = strings.TrimSpace(s)
	if s == "" {
		return doc.MMToHU(0.12)
	}
	f := strings.Fields(s)
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return doc.MMToHU(0.12)
	}
	if len(f) > 1 && strings.EqualFold(f[1], "mm") || strings.HasSuffix(s, "mm") {
		if strings.HasSuffix(f[0], "mm") {
			v, _ = strconv.ParseFloat(strings.TrimSuffix(f[0], "mm"), 64)
		}
		return doc.MMToHU(v)
	}
	return int32(v)
}

func borderLine(n *node) doc.BorderLine {
	if n == nil {
		return doc.BorderLine{}
	}
	t, ok := borderTypes[strings.ToUpper(n.attr("type"))]
	if !ok {
		t = 1
	}
	return doc.BorderLine{Type: t, Width: parseWidth(n.attr("width")), Color: parseColor(n.attr("color"))}
}

// ------------------------------------------------------------- header.xml

func (p *parser) parseHeader(root *node) {
	d := p.doc
	langIdx := map[string]int{"HANGUL": 0, "LATIN": 1, "HANJA": 2, "JAPANESE": 3, "OTHER": 4, "SYMBOL": 5, "USER": 6}
	for _, ff := range root.all("fontface", nil) {
		li, ok := langIdx[strings.ToUpper(ff.attr("lang"))]
		if !ok {
			continue
		}
		var names []string
		for _, f := range ff.children {
			if f.name != "font" {
				continue
			}
			id := f.int("id", len(names))
			for len(names) <= id {
				names = append(names, "")
			}
			names[id] = f.attr("face")
		}
		d.FaceNames[li] = names
	}
	// 테두리/배경
	for _, bf := range root.all("borderFill", nil) {
		id := bf.int("id", len(d.BorderFills)+1)
		if id <= 0 || id > 100000 {
			continue
		}
		b := &doc.BorderFill{FillColor: doc.NoColor, PatColor: doc.NoColor}
		b.Border[0] = borderLine(bf.child("leftBorder"))
		b.Border[1] = borderLine(bf.child("rightBorder"))
		b.Border[2] = borderLine(bf.child("topBorder"))
		b.Border[3] = borderLine(bf.child("bottomBorder"))
		b.Diagonal = borderLine(bf.child("diagonal"))
		if sl := bf.child("slash"); sl != nil && sl.attr("type") != "NONE" && sl.attr("type") != "" {
			b.DiagFlags |= 1
		}
		if sl := bf.child("backSlash"); sl != nil && sl.attr("type") != "NONE" && sl.attr("type") != "" {
			b.DiagFlags |= 2
		}
		if fb := bf.find("fillBrush"); fb != nil {
			if wb := fb.child("winBrush"); wb != nil {
				b.FillColor = parseColor(wb.attr("faceColor"))
				b.PatColor = parseColor(wb.attr("hatchColor"))
				if wb.has("hatchStyle") {
					b.PatType = 1
				}
			}
			if gr := fb.child("gradation"); gr != nil {
				g := &doc.Gradient{Angle: gr.int("angle", 0)}
				switch gr.attr("type") {
				case "LINEAR":
					g.Type = 1
				case "RADIAL":
					g.Type = 2
				case "CONICAL":
					g.Type = 3
				case "SQUARE":
					g.Type = 4
				}
				for _, c := range gr.children {
					if c.name == "color" {
						g.Colors = append(g.Colors, parseColor(c.attr("value")))
					}
				}
				b.Gradient = g
			}
		}
		for len(d.BorderFills) < id {
			d.BorderFills = append(d.BorderFills, nil)
		}
		d.BorderFills[id-1] = b
	}
	// 글자 모양
	cps := root.all("charPr", nil)
	for _, cp := range cps {
		id := cp.int("id", len(d.CharShapes))
		p.charIdx[id] = len(d.CharShapes)
		d.CharShapes = append(d.CharShapes, parseCharPr(cp))
	}
	// 탭
	for _, tp := range root.all("tabPr", nil) {
		td := doc.TabDef{AutoLeft: tp.bool("autoTabLeft"), AutoRight: tp.bool("autoTabRight")}
		// hp:switch 가 있으면 hp:case(실제 HWPUNIT) 값을, 없으면 2배 값으로 보고 절반
		var tabItems []*node
		half := true
		if sw := tp.find("switch"); sw != nil {
			if c := sw.child("case"); c != nil {
				tabItems = c.all("tabItem", nil)
				half = false
			}
			if len(tabItems) == 0 {
				if d := sw.child("default"); d != nil {
					tabItems = d.all("tabItem", nil)
				}
			}
		} else {
			tabItems = tp.all("tabItem", nil)
		}
		for _, ti := range tabItems {
			ts := doc.TabStop{Pos: ti.i32("pos")}
			if half {
				ts.Pos /= 2
			}
			switch ti.attr("type") {
			case "RIGHT":
				ts.Kind = 1
			case "CENTER":
				ts.Kind = 2
			case "DECIMAL":
				ts.Kind = 3
			}
			if l := ti.attr("leader"); l != "" && l != "NONE" {
				ts.Leader = borderTypes[l]
			}
			td.Tabs = append(td.Tabs, ts)
		}
		id := tp.int("id", len(d.TabDefs))
		for len(d.TabDefs) <= id && id < 10000 {
			d.TabDefs = append(d.TabDefs, doc.TabDef{})
		}
		if id < len(d.TabDefs) {
			d.TabDefs[id] = td
		}
	}
	// 문단 번호
	for _, nb := range root.all("numbering", nil) {
		n := doc.Numbering{Start: nb.int("start", 0)}
		for lv := 0; lv < 7; lv++ {
			n.Starts[lv] = 1
		}
		for _, ph := range nb.children {
			if ph.name != "paraHead" {
				continue
			}
			lv := ph.int("level", 1) - 1
			if lv < 0 || lv >= 7 {
				continue
			}
			n.Formats[lv] = ph.text
			n.Types[lv] = numFormatType(ph.attr("numFormat"))
			n.Starts[lv] = ph.int("start", 1)
		}
		id := nb.int("id", len(d.Numberings)+1)
		for len(d.Numberings) < id && id < 10000 {
			d.Numberings = append(d.Numberings, doc.Numbering{})
		}
		if id >= 1 && id <= len(d.Numberings) {
			d.Numberings[id-1] = n
		}
	}
	for _, bl := range root.all("bullet", nil) {
		b := doc.Bullet{}
		if r := []rune(bl.attr("char")); len(r) > 0 {
			b.Char = r[0]
		}
		id := bl.int("id", len(d.Bullets)+1)
		for len(d.Bullets) < id && id < 10000 {
			d.Bullets = append(d.Bullets, doc.Bullet{})
		}
		if id >= 1 && id <= len(d.Bullets) {
			d.Bullets[id-1] = b
		}
	}
	// 문단 모양
	for _, pp := range root.all("paraPr", nil) {
		id := pp.int("id", len(d.ParaShapes))
		p.paraIdx[id] = len(d.ParaShapes)
		d.ParaShapes = append(d.ParaShapes, parseParaPr(pp))
	}
}

func numFormatType(s string) int {
	switch s {
	case "DIGIT":
		return 0
	case "CIRCLED_DIGIT":
		return 1
	case "ROMAN_CAPITAL":
		return 2
	case "ROMAN_SMALL":
		return 3
	case "LATIN_CAPITAL":
		return 4
	case "LATIN_SMALL":
		return 5
	case "CIRCLED_LATIN_CAPITAL":
		return 6
	case "CIRCLED_LATIN_SMALL":
		return 7
	case "HANGUL_SYLLABLE":
		return 8
	case "CIRCLED_HANGUL_SYLLABLE":
		return 9
	case "HANGUL_JAMO":
		return 10
	case "CIRCLED_HANGUL_JAMO":
		return 11
	case "HANGUL_PHONETIC":
		return 12
	case "IDEOGRAPH":
		return 13
	case "CIRCLED_IDEOGRAPH":
		return 14
	}
	return 0
}

func langVals(n *node) (v [7]int, ok bool) {
	if n == nil {
		return v, false
	}
	keys := [7]string{"hangul", "latin", "hanja", "japanese", "other", "symbol", "user"}
	for i, k := range keys {
		v[i] = n.int(k, 0)
	}
	return v, true
}

func parseCharPr(cp *node) doc.CharShape {
	cs := doc.CharShape{BaseSize: cp.i32("height"), Color: parseColor(cp.attr("textColor")),
		ShadeColor: parseColor(cp.attr("shadeColor")), BorderFillID: uint16(cp.int("borderFillIDRef", 0))}
	if cs.Color.IsNone() {
		cs.Color = 0
	}
	if cs.BaseSize <= 0 {
		cs.BaseSize = 1000
	}
	for i := 0; i < 7; i++ {
		cs.Ratio[i], cs.RelSize[i] = 100, 100
	}
	if v, ok := langVals(cp.child("fontRef")); ok {
		for i := range v {
			cs.FaceID[i] = uint16(v[i])
		}
	}
	if v, ok := langVals(cp.child("ratio")); ok {
		for i := range v {
			cs.Ratio[i] = uint8(clamp(v[i], 1, 255))
		}
	}
	if v, ok := langVals(cp.child("spacing")); ok {
		for i := range v {
			cs.Spacing[i] = int8(clamp(v[i], -100, 100))
		}
	}
	if v, ok := langVals(cp.child("relSz")); ok {
		for i := range v {
			cs.RelSize[i] = uint8(clamp(v[i], 1, 255))
		}
	}
	if v, ok := langVals(cp.child("offset")); ok {
		for i := range v {
			cs.Offset[i] = int8(clamp(v[i], -100, 100))
		}
	}
	cs.Bold = cp.child("bold") != nil
	cs.Italic = cp.child("italic") != nil
	if u := cp.child("underline"); u != nil {
		switch u.attr("type") {
		case "BOTTOM":
			cs.Underline = doc.UnderlineBottom
		case "TOP":
			cs.Underline = doc.UnderlineTop
		case "CENTER":
			cs.Strike = true
		}
		cs.UnderColor = parseColor(u.attr("color"))
	}
	if s := cp.child("strikeout"); s != nil {
		sh := s.attr("shape")
		if sh != "" && sh != "NONE" && sh != "3D" {
			cs.Strike = true
			cs.StrikeColor = parseColor(s.attr("color"))
		}
	}
	if cs.StrikeColor == 0 || cs.StrikeColor.IsNone() {
		cs.StrikeColor = cs.Color
	}
	if cs.UnderColor.IsNone() {
		cs.UnderColor = cs.Color
	}
	if o := cp.child("outline"); o != nil && o.attr("type") != "" && o.attr("type") != "NONE" {
		cs.Outline = true
	}
	if s := cp.child("shadow"); s != nil && s.attr("type") != "" && s.attr("type") != "NONE" {
		cs.Shadow = true
	}
	cs.Emboss = cp.child("emboss") != nil
	cs.Engrave = cp.child("engrave") != nil
	cs.Superscript = cp.child("supscript") != nil
	cs.Subscript = cp.child("subscript") != nil
	return cs
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func parseParaPr(pp *node) doc.ParaShape {
	ps := doc.ParaShape{LineSpacingType: doc.LineSpacingPercent, LineSpacing: 160, TabDefID: pp.int("tabPrIDRef", 0)}
	if a := pp.child("align"); a != nil {
		switch a.attr("horizontal") {
		case "JUSTIFY":
			ps.Align = doc.AlignJustify
		case "LEFT":
			ps.Align = doc.AlignLeft
		case "RIGHT":
			ps.Align = doc.AlignRight
		case "CENTER":
			ps.Align = doc.AlignCenter
		case "DISTRIBUTE":
			ps.Align = doc.AlignDistribute
		case "DISTRIBUTE_SPACE":
			ps.Align = doc.AlignDivide
		}
	}
	if h := pp.child("heading"); h != nil {
		switch h.attr("type") {
		case "OUTLINE":
			ps.HeadType = doc.HeadOutline
		case "NUMBER":
			ps.HeadType = doc.HeadNumber
		case "BULLET":
			ps.HeadType = doc.HeadBullet
		}
		ps.HeadID = h.int("idRef", 0)
		ps.HeadLevel = h.int("level", 0)
	}
	if b := pp.child("breakSetting"); b != nil {
		ps.BreakLatinWord = b.attr("breakLatinWord") != "BREAK_WORD"
		ps.BreakHangulWord = b.attr("breakNonLatinWord") == "KEEP_WORD"
		ps.WidowOrphan = b.bool("widowOrphan")
		ps.KeepWithNext = b.bool("keepWithNext")
		ps.KeepLines = b.bool("keepLines")
		ps.PageBreakBefore = b.bool("pageBreakBefore")
	}
	// 여백: hp:switch 의 hp:case(HwpUnitChar) 값은 실제 HWPUNIT, hp:default 는 2배 값
	var margin, spacing *node
	half := false
	if sw := pp.child("switch"); sw != nil {
		if c := sw.child("case"); c != nil {
			margin, spacing = c.child("margin"), c.child("lineSpacing")
		}
		if margin == nil {
			if d := sw.child("default"); d != nil {
				margin, spacing = d.child("margin"), d.child("lineSpacing")
				half = true
			}
		}
	}
	if margin == nil {
		// 구버전(hp:switch 없음)은 2배 값
		margin = pp.child("margin")
		half = true
	}
	if spacing == nil {
		spacing = pp.child("lineSpacing")
	}
	if margin != nil {
		get := func(name string) int32 {
			c := margin.child(name)
			if c == nil {
				return 0
			}
			v := c.i32("value")
			if half {
				v /= 2
			}
			return v
		}
		ps.Indent = get("intent")
		ps.LeftMargin = get("left")
		ps.RightMargin = get("right")
		ps.SpaceBefore = get("prev")
		ps.SpaceAfter = get("next")
	}
	if spacing != nil {
		switch spacing.attr("type") {
		case "FIXED":
			ps.LineSpacingType = doc.LineSpacingFixed
		case "BETWEEN_LINES", "BETWEENLINES":
			ps.LineSpacingType = doc.LineSpacingBetween
		case "AT_LEAST":
			ps.LineSpacingType = doc.LineSpacingAtLeast
		}
		ps.LineSpacing = spacing.i32("value")
		if half && ps.LineSpacingType != doc.LineSpacingPercent {
			ps.LineSpacing /= 2
		}
	}
	if b := pp.child("border"); b != nil {
		ps.BorderFillID = b.int("borderFillIDRef", 0)
		ps.BorderOffset = [4]int32{b.i32("offsetLeft"), b.i32("offsetRight"), b.i32("offsetTop"), b.i32("offsetBottom")}
		ps.BorderConnect = b.bool("connect")
	}
	return ps
}

// ------------------------------------------------------------- section

func (p *parser) parseSection(sec *node) *doc.Section {
	s := &doc.Section{Page: doc.DefaultPageDef(), Columns: doc.ColumnDef{Count: 1}}
	sp := &secState{p: p, sec: s}
	for _, c := range sec.children {
		if c.name == "p" {
			s.Paras = append(s.Paras, sp.parsePara(c))
		}
	}
	return s
}

type secState struct {
	p         *parser
	sec       *doc.Section
	gotSecPr  bool
	gotColDef bool
}

func (sp *secState) charShape(id int) int {
	if i, ok := sp.p.charIdx[id]; ok {
		return i
	}
	return 0
}

func (sp *secState) parseParas(n *node) []*doc.Para {
	var ps []*doc.Para
	if n == nil {
		return nil
	}
	for _, c := range n.children {
		if c.name == "p" {
			ps = append(ps, sp.parsePara(c))
		}
	}
	return ps
}

func (sp *secState) parsePara(pn *node) *doc.Para {
	para := &doc.Para{Style: pn.int("styleIDRef", 0), PageBreak: pn.bool("pageBreak"), ColBreak: pn.bool("columnBreak")}
	if i, ok := sp.p.paraIdx[pn.int("paraPrIDRef", 0)]; ok {
		para.ParaShape = i
	}
	var text []uint16
	addCtrl := func(code uint16, c doc.Control) {
		pos := len(text)
		text = append(text, code)
		for k := 0; k < 7; k++ {
			text = append(text, doc.ChFiller)
		}
		if c != nil {
			if para.Controls == nil {
				para.Controls = map[int]doc.Control{}
			}
			para.Controls[pos] = c
		}
	}
	for _, run := range pn.children {
		switch run.name {
		case "run":
			cs := sp.charShape(run.int("charPrIDRef", 0))
			if len(para.CharRuns) == 0 || para.CharRuns[len(para.CharRuns)-1].Shape != cs {
				if len(para.CharRuns) > 0 && para.CharRuns[len(para.CharRuns)-1].Pos == len(text) {
					para.CharRuns[len(para.CharRuns)-1].Shape = cs
				} else {
					para.CharRuns = append(para.CharRuns, doc.CharRun{Pos: len(text), Shape: cs})
				}
			}
			for _, el := range run.children {
				switch el.name {
				case "secPr":
					sp.parseSecPr(el)
					addCtrl(2, &doc.SectionDef{})
					// secPr 안의 colPr (구버전)
				case "ctrl":
					for _, c := range el.children {
						code, ctrl := sp.parseCtrl(c)
						if code != 0 {
							addCtrl(code, ctrl)
						}
					}
				case "t":
					for _, pt := range el.parts {
						if pt.child == nil {
							text = append(text, utf16.Encode([]rune(pt.text))...)
							continue
						}
						switch pt.child.name {
						case "tab":
							addCtrl(9, nil)
						case "lineBreak":
							text = append(text, doc.ChLineBreak)
						case "hyphen":
							text = append(text, doc.ChHyphen)
						case "nbSpace":
							text = append(text, doc.ChNbSpace)
						case "fwSpace":
							text = append(text, doc.ChFwSpace)
						case "titleMark":
							addCtrl(8, nil)
						}
					}
				case "tbl":
					addCtrl(11, sp.parseTable(el))
				case "pic":
					addCtrl(11, sp.parsePicture(el))
				case "rect", "ellipse", "line", "polygon", "arc", "curve", "connectLine", "container":
					addCtrl(11, sp.parseShape(el))
				case "equation":
					eq := &doc.Equation{Obj: objPos(el)}
					if sc := el.child("script"); sc != nil {
						eq.Script = sc.text
					}
					eq.Color = parseColor(el.attr("textColor"))
					eq.Size = el.i32("baseUnit")
					addCtrl(11, eq)
				case "ole", "textart", "video", "chart":
					addCtrl(11, &doc.Unknown{ID: el.name})
				}
			}
		case "linesegarray":
			for _, ls := range run.children {
				if ls.name != "lineseg" {
					continue
				}
				para.LineSegs = append(para.LineSegs, doc.LineSeg{
					TextPos: ls.int("textpos", 0), VertPos: ls.i32("vertpos"), LineHeight: ls.i32("vertsize"),
					TextHeight: ls.i32("textheight"), Baseline: ls.i32("baseline"), Spacing: ls.i32("spacing"),
					HorzPos: ls.i32("horzpos"), HorzSize: ls.i32("horzsize"), Flags: uint32(ls.int("flags", 0)),
				})
			}
		}
	}
	text = append(text, doc.ChParaEnd)
	para.Text = text
	if len(para.CharRuns) == 0 {
		para.CharRuns = []doc.CharRun{{Pos: 0, Shape: 0}}
	}
	return para
}

func (sp *secState) parseSecPr(el *node) {
	if sp.gotSecPr {
		return
	}
	sp.gotSecPr = true
	s := sp.sec
	if pp := el.child("pagePr"); pp != nil {
		pd := doc.DefaultPageDef()
		pd.Width = pp.i32("width")
		pd.Height = pp.i32("height")
		// HWPX 는 이름과 반대로 NARROWLY 가 가로 방향 (한글 관례), 크기는 세로 기준
		pd.Landscape = pp.attr("landscape") == "NARROWLY"
		switch pp.attr("gutterType") {
		case "LEFT_RIGHT":
			pd.GutterType = 1
		case "TOP_BOTTOM":
			pd.GutterType = 2
		}
		if m := pp.child("margin"); m != nil {
			pd.Left, pd.Right = m.i32("left"), m.i32("right")
			pd.Top, pd.Bottom = m.i32("top"), m.i32("bottom")
			pd.Header, pd.Footer = m.i32("header"), m.i32("footer")
			pd.Gutter = m.i32("gutter")
		}
		if pd.Width > 0 && pd.Height > 0 {
			s.Page = pd
		}
	}
	s.TabStop = el.i32("tabStop")
	s.OutlineNum = el.int("outlineShapeIDRef", 0)
	if sn := el.child("startNum"); sn != nil {
		s.PageStartNum = sn.int("page", 0)
		switch sn.attr("pageStartsOn") {
		case "EVEN":
			s.PageStartsOn = 1
		case "ODD":
			s.PageStartsOn = 2
		}
	}
	if v := el.child("visibility"); v != nil {
		s.HideFirstHeader = v.bool("hideFirstHeader")
		s.HideFirstFooter = v.bool("hideFirstFooter")
		s.HideFirstPageNum = v.bool("hideFirstPageNum")
	}
	for _, pb := range el.children {
		if pb.name == "pageBorderFill" && (pb.attr("type") == "BOTH" || pb.attr("type") == "") {
			b := &doc.PageBorder{BorderFillID: pb.int("borderFillIDRef", 0), FromPaper: pb.attr("textBorder") == "PAPER"}
			if o := pb.child("offset"); o != nil {
				b.Offset = [4]int32{o.i32("left"), o.i32("right"), o.i32("top"), o.i32("bottom")}
			}
			s.PageBorder = b
			break
		}
	}
	if cp := el.find("colPr"); cp != nil {
		sp.applyColPr(cp)
	}
}

func colDef(cp *node) doc.ColumnDef {
	cd := doc.ColumnDef{Count: cp.int("colCount", 1), Gap: cp.i32("sameGap")}
	if cd.Count < 1 {
		cd.Count = 1
	}
	if !cp.bool("sameSz") && cd.Count > 1 {
		for _, c := range cp.children {
			if c.name == "colSz" {
				cd.Widths = append(cd.Widths, c.i32("width"))
				cd.Gaps = append(cd.Gaps, c.i32("gap"))
			}
		}
	}
	if ln := cp.child("colLine"); ln != nil {
		cd.Line = borderLine(ln)
	}
	return cd
}

func (sp *secState) applyColPr(cp *node) {
	if sp.gotColDef {
		return
	}
	sp.gotColDef = true
	sp.sec.Columns = colDef(cp)
}

func (sp *secState) parseCtrl(c *node) (uint16, doc.Control) {
	switch c.name {
	case "colPr":
		cd := colDef(c)
		sp.applyColPr(c)
		return 2, &doc.ColumnCtrl{Def: cd}
	case "header", "footer":
		hf := &doc.HeaderFooter{IsFooter: c.name == "footer"}
		switch c.attr("applyPageType") {
		case "EVEN":
			hf.Apply = 1
		case "ODD":
			hf.Apply = 2
		}
		if sl := c.child("subList"); sl != nil {
			hf.Height = sl.i32("textHeight")
			hf.Paras = sp.parseParas(sl)
		}
		return 16, hf
	case "footNote", "endNote":
		fn := &doc.Footnote{Endnote: c.name == "endNote", Number: c.int("number", 0)}
		fn.Paras = sp.parseParas(c.child("subList"))
		return 17, fn
	case "autoNum":
		an := &doc.AutoNum{Kind: numKind(c.attr("numType"))}
		if f := c.child("autoNumFormat"); f != nil {
			an.Format = numFormatType(f.attr("type"))
			an.Prefix = f.attr("prefixChar")
			an.Suffix = f.attr("suffixChar")
		}
		return 18, an
	case "newNum":
		return 21, &doc.NewNum{Kind: numKind(c.attr("numType")), Num: c.int("num", 1)}
	case "pageNum":
		pn := &doc.PageNumPos{Format: numFormatType(c.attr("formatType")), Dash: c.attr("sideChar")}
		pos := map[string]int{"NONE": 0, "TOP_LEFT": 1, "TOP_CENTER": 2, "TOP_RIGHT": 3, "BOTTOM_LEFT": 4,
			"BOTTOM_CENTER": 5, "BOTTOM_RIGHT": 6, "OUTSIDE_TOP": 7, "OUTSIDE_BOTTOM": 8, "INSIDE_TOP": 9, "INSIDE_BOTTOM": 10}
		pn.Pos = pos[c.attr("pos")]
		return 21, pn
	case "pageHiding":
		return 21, &doc.PageHide{Header: c.bool("hideHeader"), Footer: c.bool("hideFooter"),
			MasterPage: c.bool("hideMasterPage"), Border: c.bool("hideBorder"), Fill: c.bool("hideFill"), PageNum: c.bool("hidePageNum")}
	case "fieldBegin":
		return 3, &doc.FieldBegin{Kind: c.attr("type")}
	case "fieldEnd":
		return 4, &doc.FieldEnd{}
	case "bookmark", "indexmark":
		return 22, nil
	case "hiddenComment":
		return 15, nil
	case "dutmal", "compose":
		return 23, nil
	case "pageNumCtrl":
		return 21, nil
	}
	return 0, nil
}

func numKind(s string) int {
	switch s {
	case "PAGE":
		return doc.AutoNumPage
	case "FOOTNOTE":
		return doc.AutoNumFootnote
	case "ENDNOTE":
		return doc.AutoNumEndnote
	case "PICTURE":
		return doc.AutoNumPicture
	case "TABLE":
		return doc.AutoNumTable
	case "EQUATION":
		return doc.AutoNumEquation
	case "TOTAL_PAGE":
		return doc.AutoNumTotalPage
	}
	return doc.AutoNumPage
}

func objPos(el *node) doc.ObjPos {
	o := doc.ObjPos{}
	if sz := el.child("sz"); sz != nil {
		o.Width, o.Height = sz.i32("width"), sz.i32("height")
	}
	if ps := el.child("pos"); ps != nil {
		o.TreatAsChar = ps.bool("treatAsChar")
		o.AffectLine = ps.bool("affectLSpacing")
		o.FlowWithText = ps.bool("flowWithText")
		o.AllowOverlap = ps.bool("allowOverlap")
		switch ps.attr("vertRelTo") {
		case "PAPER":
			o.VertRel = doc.RelPaper
		case "PAGE":
			o.VertRel = doc.RelPage
		default:
			o.VertRel = doc.RelPara
		}
		switch ps.attr("horzRelTo") {
		case "PAPER":
			o.HorzRel = doc.RelPaper
		case "PAGE":
			o.HorzRel = doc.RelPage
		case "COLUMN":
			o.HorzRel = doc.RelColumn
		default:
			o.HorzRel = doc.RelPara
		}
		al := map[string]int{"TOP": 0, "LEFT": 0, "CENTER": 1, "BOTTOM": 2, "RIGHT": 2, "INSIDE": 3, "OUTSIDE": 4}
		o.VertAlign = al[ps.attr("vertAlign")]
		o.HorzAlign = al[ps.attr("horzAlign")]
		o.VertOffset = int32(uint32(ps.int("vertOffset", 0)))
		o.HorzOffset = int32(uint32(ps.int("horzOffset", 0)))
	}
	if om := el.child("outMargin"); om != nil {
		o.OutMargin = [4]int32{om.i32("left"), om.i32("right"), om.i32("top"), om.i32("bottom")}
	}
	switch el.attr("textWrap") {
	case "SQUARE":
		o.Wrap = doc.WrapSquare
	case "TOP_AND_BOTTOM":
		o.Wrap = doc.WrapTopBottom
	case "BEHIND_TEXT":
		o.Wrap = doc.WrapBehind
	case "IN_FRONT_OF_TEXT":
		o.Wrap = doc.WrapFront
	}
	o.ZOrder = el.i32("zOrder")
	return o
}

func (sp *secState) caption(el *node) *doc.Caption {
	c := el.child("caption")
	if c == nil {
		return nil
	}
	cap := &doc.Caption{Width: c.i32("width"), Gap: c.i32("gap")}
	switch c.attr("side") {
	case "LEFT":
		cap.Side = 0
	case "RIGHT":
		cap.Side = 1
	case "TOP":
		cap.Side = 2
	default:
		cap.Side = 3
	}
	cap.Paras = sp.parseParas(c.child("subList"))
	return cap
}

func (sp *secState) parseTable(el *node) *doc.Table {
	t := &doc.Table{Obj: objPos(el), Rows: el.int("rowCnt", 0), Cols: el.int("colCnt", 0),
		CellSpacing: el.i32("cellSpacing"), BorderFillID: el.int("borderFillIDRef", 0), RepeatHeader: el.bool("repeatHeader")}
	switch el.attr("pageBreak") {
	case "CELL":
		t.PageBreak = 1
	case "TABLE":
		t.PageBreak = 2
	}
	if im := el.child("inMargin"); im != nil {
		t.Padding = [4]int32{im.i32("left"), im.i32("right"), im.i32("top"), im.i32("bottom")}
	}
	t.Caption = sp.caption(el)
	for _, tr := range el.children {
		if tr.name != "tr" {
			continue
		}
		n := 0
		for _, tc := range tr.children {
			if tc.name != "tc" {
				continue
			}
			n++
			c := &doc.Cell{BorderFillID: tc.int("borderFillIDRef", 0), Header: tc.bool("header"), ColSpan: 1, RowSpan: 1}
			if a := tc.child("cellAddr"); a != nil {
				c.Col, c.Row = a.int("colAddr", 0), a.int("rowAddr", 0)
			}
			if s := tc.child("cellSpan"); s != nil {
				c.ColSpan, c.RowSpan = s.int("colSpan", 1), s.int("rowSpan", 1)
			}
			if c.ColSpan < 1 {
				c.ColSpan = 1
			}
			if c.RowSpan < 1 {
				c.RowSpan = 1
			}
			if s := tc.child("cellSz"); s != nil {
				c.Width, c.Height = s.i32("width"), s.i32("height")
			}
			if m := tc.child("cellMargin"); m != nil {
				c.Margin = [4]int32{m.i32("left"), m.i32("right"), m.i32("top"), m.i32("bottom")}
			}
			if !tc.bool("hasMargin") {
				c.Margin = t.Padding
			}
			if sl := tc.child("subList"); sl != nil {
				switch sl.attr("vertAlign") {
				case "CENTER":
					c.VAlign = 1
				case "BOTTOM":
					c.VAlign = 2
				}
				c.Paras = sp.parseParas(sl)
			}
			t.Cells = append(t.Cells, c)
		}
		t.RowCellCount = append(t.RowCellCount, n)
	}
	return t
}

func (sp *secState) parsePicture(el *node) *doc.Picture {
	pic := &doc.Picture{Obj: objPos(el)}
	if img := el.find("img"); img != nil {
		ref := img.attr("binaryItemIDRef")
		pic.BinRef = ref
		sp.p.loadBin(ref)
	}
	if c := el.child("imgClip"); c != nil {
		pic.Crop = [4]int32{c.i32("left"), c.i32("top"), c.i32("right"), c.i32("bottom")}
	}
	if d := el.child("imgDim"); d != nil {
		pic.ImgW, pic.ImgH = d.i32("dimwidth"), d.i32("dimheight")
	}
	if ls := el.child("lineShape"); ls != nil {
		pic.Border = shapeLine(ls)
	}
	pic.Caption = sp.caption(el)
	return pic
}

func shapeLine(ls *node) doc.BorderLine {
	if ls == nil {
		return doc.BorderLine{}
	}
	st := strings.ToUpper(ls.attr("style"))
	t, ok := borderTypes[st]
	if !ok {
		t = 1
	}
	w := ls.i32("width")
	if w <= 0 {
		t = 0
	}
	return doc.BorderLine{Type: t, Width: w, Color: parseColor(ls.attr("color"))}
}

func (p *parser) loadBin(ref string) {
	if ref == "" {
		return
	}
	if _, ok := p.doc.Bin[ref]; ok {
		return
	}
	href := p.manifest[ref]
	if href == "" {
		// 매니페스트가 없으면 BinData/ref.* 검색
		for name := range p.files {
			if strings.HasPrefix(name, "BinData/"+ref+".") {
				href = name
				break
			}
		}
	}
	if href == "" {
		return
	}
	b, err := p.read(href)
	if err != nil {
		b, err = p.read("Contents/" + href)
		if err != nil {
			return
		}
	}
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(href)), ".")
	p.doc.Bin[ref] = &doc.BinData{Ext: ext, Data: b}
}

// renderMatrix 는 renderingInfo 의 변환 행렬 합성.
func renderMatrix(el *node) [6]float64 {
	m := [6]float64{1, 0, 0, 0, 1, 0}
	ri := el.child("renderingInfo")
	if ri == nil {
		return m
	}
	first := true
	for _, c := range ri.children {
		switch c.name {
		case "transMatrix", "scaMatrix", "rotMatrix":
			var x [6]float64
			for k := 0; k < 6; k++ {
				v, _ := strconv.ParseFloat(c.attr(fmt.Sprintf("e%d", k+1)), 64)
				x[k] = v
			}
			if first {
				m = x
				first = false
			} else {
				m = mulM(m, x)
			}
		}
	}
	return m
}

func mulM(a, b [6]float64) [6]float64 {
	return [6]float64{
		a[0]*b[0] + a[1]*b[3], a[0]*b[1] + a[1]*b[4], a[0]*b[2] + a[1]*b[5] + a[2],
		a[3]*b[0] + a[4]*b[3], a[3]*b[1] + a[4]*b[4], a[3]*b[2] + a[4]*b[5] + a[5],
	}
}

func bboxOf(m [6]float64, w, h float64) (x, y, bw, bh int32) {
	minx, miny := math.Inf(1), math.Inf(1)
	maxx, maxy := math.Inf(-1), math.Inf(-1)
	for _, pt := range [4][2]float64{{0, 0}, {w, 0}, {0, h}, {w, h}} {
		px := m[0]*pt[0] + m[1]*pt[1] + m[2]
		py := m[3]*pt[0] + m[4]*pt[1] + m[5]
		minx, miny = math.Min(minx, px), math.Min(miny, py)
		maxx, maxy = math.Max(maxx, px), math.Max(maxy, py)
	}
	return int32(math.Round(minx)), int32(math.Round(miny)), int32(math.Round(maxx - minx)), int32(math.Round(maxy - miny))
}

func (sp *secState) parseShape(el *node) *doc.Shape {
	sh := &doc.Shape{Obj: objPos(el), Fill: doc.NoColor, Kind: doc.ShapeOther}
	switch el.name {
	case "rect":
		sh.Kind = doc.ShapeRect
		sh.Radius = el.int("ratio", 0)
	case "ellipse":
		sh.Kind = doc.ShapeEllipse
	case "line", "connectLine":
		sh.Kind = doc.ShapeLine
	case "polygon":
		sh.Kind = doc.ShapePolygon
	case "arc":
		sh.Kind = doc.ShapeArc
	case "curve":
		sh.Kind = doc.ShapeCurve
	case "container":
		sh.Kind = doc.ShapeContainer
	}
	sh.Line = shapeLine(el.child("lineShape"))
	if fb := el.child("fillBrush"); fb != nil {
		if wb := fb.child("winBrush"); wb != nil {
			sh.Fill = parseColor(wb.attr("faceColor"))
		}
	}
	org := el.child("orgSz")
	ow, oh := float64(0), float64(0)
	if org != nil {
		ow, oh = float64(org.int("width", 0)), float64(org.int("height", 0))
	}
	m := renderMatrix(el)
	if ow > 0 && oh > 0 {
		_, _, sh.OrigW, sh.OrigH = bboxOf(m, ow, oh)
	}
	switch sh.Kind {
	case doc.ShapeLine:
		if s, e := el.child("startPt"), el.child("endPt"); s != nil && e != nil {
			sh.Points = [][2]int32{{s.i32("x"), s.i32("y")}, {e.i32("x"), e.i32("y")}}
		}
	case doc.ShapePolygon, doc.ShapeCurve:
		for _, c := range el.children {
			if c.name == "pt" {
				sh.Points = append(sh.Points, [2]int32{c.i32("x"), c.i32("y")})
			} else if c.name == "seg" {
				sh.Points = append(sh.Points, [2]int32{c.i32("x1"), c.i32("y1")})
			}
		}
	case doc.ShapeContainer:
		for _, c := range el.children {
			var ch *doc.ShapeChild
			switch c.name {
			case "pic":
				ch = &doc.ShapeChild{Picture: sp.parsePicture(c)}
			case "rect", "ellipse", "line", "polygon", "arc", "curve", "connectLine", "container":
				ch = &doc.ShapeChild{Shape: sp.parseShape(c)}
			default:
				continue
			}
			cm := renderMatrix(c)
			cw, chh := 0.0, 0.0
			if o := c.child("orgSz"); o != nil {
				cw, chh = float64(o.int("width", 0)), float64(o.int("height", 0))
			}
			ch.X, ch.Y, ch.W, ch.H = bboxOf(cm, cw, chh)
			if ch.W <= 0 || ch.H <= 0 {
				if off := c.child("offset"); off != nil {
					ch.X, ch.Y = off.i32("x"), off.i32("y")
				}
				if cs := c.child("curSz"); cs != nil {
					ch.W, ch.H = cs.i32("width"), cs.i32("height")
				}
			}
			sh.Children = append(sh.Children, ch)
		}
	}
	// 점 좌표 → 경계상자 내부 좌표
	if len(sh.Points) > 0 && ow > 0 && oh > 0 {
		bx, by, _, _ := bboxOf(m, ow, oh)
		for i, pt := range sh.Points {
			x := m[0]*float64(pt[0]) + m[1]*float64(pt[1]) + m[2]
			y := m[3]*float64(pt[0]) + m[4]*float64(pt[1]) + m[5]
			sh.Points[i] = [2]int32{int32(math.Round(x)) - bx, int32(math.Round(y)) - by}
		}
	}
	if dt := el.child("drawText"); dt != nil {
		if tm := dt.child("textMargin"); tm != nil {
			sh.TextMargin = [4]int32{tm.i32("left"), tm.i32("right"), tm.i32("top"), tm.i32("bottom")}
		}
		if sl := dt.child("subList"); sl != nil {
			switch sl.attr("vertAlign") {
			case "CENTER":
				sh.TextVAlign = 1
			case "BOTTOM":
				sh.TextVAlign = 2
			}
			sh.Paras = sp.parseParas(sl)
		}
	}
	sh.Caption = sp.caption(el)
	return sh
}
