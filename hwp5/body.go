package hwp5

import (
	"encoding/binary"
	"fmt"
	"math"

	"hwpviewer/doc"
)

func ctrlID(a, b, c, d byte) uint32 {
	return uint32(a)<<24 | uint32(b)<<16 | uint32(c)<<8 | uint32(d)
}

var (
	idSecd = ctrlID('s', 'e', 'c', 'd')
	idCold = ctrlID('c', 'o', 'l', 'd')
	idTbl  = ctrlID('t', 'b', 'l', ' ')
	idGso  = ctrlID('g', 's', 'o', ' ')
	idEqed = ctrlID('e', 'q', 'e', 'd')
	idHead = ctrlID('h', 'e', 'a', 'd')
	idFoot = ctrlID('f', 'o', 'o', 't')
	idFn   = ctrlID('f', 'n', ' ', ' ')
	idEn   = ctrlID('e', 'n', ' ', ' ')
	idAtno = ctrlID('a', 't', 'n', 'o')
	idNwno = ctrlID('n', 'w', 'n', 'o')
	idPgnp = ctrlID('p', 'g', 'n', 'p')
	idPghd = ctrlID('p', 'g', 'h', 'd')

	idPic = ctrlID('$', 'p', 'i', 'c')
	idRec = ctrlID('$', 'r', 'e', 'c')
	idLin = ctrlID('$', 'l', 'i', 'n')
	idEll = ctrlID('$', 'e', 'l', 'l')
	idPol = ctrlID('$', 'p', 'o', 'l')
	idArc = ctrlID('$', 'a', 'r', 'c')
	idCur = ctrlID('$', 'c', 'u', 'r')
	idCon = ctrlID('$', 'c', 'o', 'n')
)

func idString(id uint32) string {
	return string([]byte{byte(id >> 24), byte(id >> 16), byte(id >> 8), byte(id)})
}

// 섹션 파싱 상태
type secParser struct {
	p    *parser
	recs []record
	i    int
	sec  *doc.Section
	// 첫 구역 정의를 섹션에 반영
	gotSecd   bool
	gotColDef bool
}

// end 는 i 위치 레코드의 하위 트리 끝(다음 형제) 인덱스.
func (s *secParser) end(i int) int {
	lv := s.recs[i].level
	j := i + 1
	for j < len(s.recs) && s.recs[j].level > lv {
		j++
	}
	return j
}

func (p *parser) parseSection(recs []record) *doc.Section {
	s := &secParser{p: p, recs: recs, sec: &doc.Section{Page: doc.DefaultPageDef(), Columns: doc.ColumnDef{Count: 1}}}
	for s.i < len(recs) {
		r := recs[s.i]
		if r.tag == tagParaHeader && r.level == 0 {
			s.sec.Paras = append(s.sec.Paras, s.parsePara())
		} else {
			s.i++
		}
	}
	return s.sec
}

// parseParaList 는 현재 위치부터 같은 level 의 문단을 count 개(음수면 끝까지) 읽는다.
func (s *secParser) parseParaList(level uint16, count int, limit int) []*doc.Para {
	var paras []*doc.Para
	for s.i < limit && (count < 0 || len(paras) < count) {
		r := s.recs[s.i]
		if r.tag != tagParaHeader || r.level != level {
			break
		}
		paras = append(paras, s.parsePara())
	}
	return paras
}

func (s *secParser) parsePara() *doc.Para {
	hdr := s.recs[s.i]
	end := s.end(s.i)
	s.i++
	para := &doc.Para{}
	r := newRd(hdr.data)
	nChars := int(r.u32() & 0x7FFFFFFF)
	r.u32() // control mask
	para.ParaShape = int(r.u16())
	para.Style = int(r.u8())
	brk := r.u8()
	para.PageBreak = brk&0x04 != 0
	para.ColBreak = brk&0x08 != 0
	_ = nChars

	var ctrls []doc.Control
	for s.i < end {
		rec := s.recs[s.i]
		if rec.level != hdr.level+1 {
			s.i++
			continue
		}
		switch rec.tag {
		case tagParaText:
			n := len(rec.data) / 2
			para.Text = make([]uint16, n)
			for k := 0; k < n; k++ {
				para.Text[k] = binary.LittleEndian.Uint16(rec.data[k*2:])
			}
			s.i++
		case tagParaCharShape:
			rr := newRd(rec.data)
			for rr.left() >= 8 {
				pos := int(rr.u32())
				id := int(rr.u32())
				para.CharRuns = append(para.CharRuns, doc.CharRun{Pos: pos, Shape: id})
			}
			s.i++
		case tagParaLineSeg:
			rr := newRd(rec.data)
			for rr.left() >= 36 {
				ls := doc.LineSeg{}
				ls.TextPos = int(rr.u32())
				ls.VertPos = rr.i32()
				ls.LineHeight = rr.i32()
				ls.TextHeight = rr.i32()
				ls.Baseline = rr.i32()
				ls.Spacing = rr.i32()
				ls.HorzPos = rr.i32()
				ls.HorzSize = rr.i32()
				ls.Flags = rr.u32()
				para.LineSegs = append(para.LineSegs, ls)
			}
			s.i++
		case tagCtrlHeader:
			ctrls = append(ctrls, s.parseCtrl())
		default:
			s.i++
		}
	}
	s.i = end
	// 8칸 제어문자 정규화 + 확장 컨트롤 매핑
	ci := 0
	for k := 0; k < len(para.Text); k++ {
		c := para.Text[k]
		if c < 32 && doc.IsCtrl8(c) {
			isExt := c != 4 && c != 5 && c != 6 && c != 7 && c != 8 && c != 9 && c != 19 && c != 20
			if isExt && ci < len(ctrls) {
				if para.Controls == nil {
					para.Controls = map[int]doc.Control{}
				}
				if ctrls[ci] != nil {
					para.Controls[k] = ctrls[ci]
				}
				ci++
			}
			for j := 1; j < 8 && k+j < len(para.Text); j++ {
				para.Text[k+j] = doc.ChFiller
			}
			k += 7
		}
	}
	return para
}

func (s *secParser) parseCtrl() doc.Control {
	start := s.i
	end := s.end(start)
	rec := s.recs[start]
	r := newRd(rec.data)
	id := r.u32()
	defer func() { s.i = end }()
	switch id {
	case idSecd:
		s.parseSecd(r, start, end)
		return &doc.SectionDef{}
	case idCold:
		cd := parseColDef(r)
		if !s.gotColDef {
			s.sec.Columns = cd
			s.gotColDef = true
		}
		return &doc.ColumnCtrl{Def: cd}
	case idTbl:
		return s.parseTable(r, start, end)
	case idGso:
		return s.parseGso(r, start, end)
	case idEqed:
		eq := &doc.Equation{Obj: parseObjPos(r)}
		for k := start + 1; k < end; k++ {
			if s.recs[k].tag == tagEqEdit {
				er := newRd(s.recs[k].data)
				er.u32()
				eq.Script = er.str()
				eq.Size = er.i32()
				eq.Color = colorRef(er.u32())
			}
		}
		return eq
	case idHead, idFoot:
		hf := &doc.HeaderFooter{IsFooter: id == idFoot}
		hf.Apply = int(r.u32())
		s.i = start + 1
		for s.i < end {
			lr := s.recs[s.i]
			if lr.tag == tagListHeader {
				lh := newRd(lr.data)
				lh.i32()
				lh.u32()
				lh.u32()
				hf.Height = lh.i32()
				s.i++
				hf.Paras = s.parseParaList(lr.level, -1, end)
				break
			}
			s.i++
		}
		return hf
	case idFn, idEn:
		fn := &doc.Footnote{Endnote: id == idEn}
		fn.Number = int(r.u32())
		s.i = start + 1
		for s.i < end {
			lr := s.recs[s.i]
			if lr.tag == tagListHeader {
				s.i++
				fn.Paras = s.parseParaList(lr.level, -1, end)
				break
			}
			s.i++
		}
		return fn
	case idAtno:
		prop := r.u32()
		r.u16()
		an := &doc.AutoNum{Kind: int(prop & 0xF), Format: int((prop >> 4) & 0xFF)}
		r.wchar()
		an.Prefix = r.wchar()
		an.Suffix = r.wchar()
		return an
	case idNwno:
		prop := r.u32()
		return &doc.NewNum{Kind: int(prop & 0xF), Num: int(r.u16())}
	case idPgnp:
		prop := r.u32()
		pn := &doc.PageNumPos{Format: int(prop & 0xFF), Pos: int((prop >> 8) & 0xF)}
		r.u16() // 번호? (hwplib: number)
		pn.Dash = r.wchar()
		pn.Prefix = r.wchar()
		pn.Suffix = r.wchar()
		// hwplib 기준: 사용자기호, 앞장식, 뒤장식
		return pn
	case idPghd:
		prop := r.u32()
		return &doc.PageHide{Header: prop&1 != 0, Footer: prop&2 != 0, MasterPage: prop&4 != 0,
			Border: prop&8 != 0, Fill: prop&16 != 0, PageNum: prop&32 != 0}
	}
	return &doc.Unknown{ID: idString(id)}
}

func (s *secParser) parseSecd(r *rd, start, end int) {
	prop := r.u32()
	r.u16() // column gap
	r.u16()
	r.u16()
	defTab := r.u32()       // default tab
	outline := int(r.u16()) // 개요 번호 ID
	pageStart := int(r.u16())
	first := !s.gotSecd
	if first {
		s.sec.TabStop = int32(defTab)
		s.sec.OutlineNum = outline
		s.sec.PageStartNum = pageStart
		if t := int((prop >> 20) & 3); t == 1 || t == 2 {
			s.sec.PageStartsOn = t
		}
		s.sec.HideFirstHeader = prop&1 != 0
		s.sec.HideFirstFooter = prop&2 != 0
		s.sec.HideFirstPageNum = prop&32 != 0
	}
	pbf := 0
	for k := start + 1; k < end; k++ {
		rec := s.recs[k]
		if rec.level != s.recs[start].level+1 {
			continue
		}
		rr := newRd(rec.data)
		switch rec.tag {
		case tagPageDef:
			if !first {
				continue
			}
			pd := doc.PageDef{}
			pd.Width = rr.i32()
			pd.Height = rr.i32()
			pd.Left = rr.i32()
			pd.Right = rr.i32()
			pd.Top = rr.i32()
			pd.Bottom = rr.i32()
			pd.Header = rr.i32()
			pd.Footer = rr.i32()
			pd.Gutter = rr.i32()
			pp := rr.u32()
			pd.Landscape = pp&1 != 0
			pd.GutterType = int((pp >> 1) & 3)
			if pd.Width > 0 && pd.Height > 0 {
				s.sec.Page = pd
			}
		case tagPageBorderFill:
			if pbf == 0 && first {
				pp := rr.u32()
				pb := &doc.PageBorder{FromPaper: pp&1 != 0}
				for q := 0; q < 4; q++ {
					pb.Offset[q] = int32(rr.u16())
				}
				pb.BorderFillID = int(rr.u16())
				s.sec.PageBorder = pb
			}
			pbf++
		}
	}
	s.gotSecd = true
}

func parseColDef(r *rd) doc.ColumnDef {
	prop := r.u16()
	cd := doc.ColumnDef{Count: int((prop >> 2) & 0xFF)}
	same := prop&(1<<12) != 0
	if cd.Count < 1 {
		cd.Count = 1
	}
	if cd.Count < 2 || same {
		cd.Gap = int32(r.u16())
		r.u16()
	} else {
		r.u16()
		for i := 0; i < cd.Count; i++ {
			cd.Widths = append(cd.Widths, int32(r.u16()))
			cd.Gaps = append(cd.Gaps, int32(r.u16()))
		}
	}
	cd.Line = parseBorderLine(r)
	return cd
}

func parseObjPos(r *rd) doc.ObjPos {
	o := doc.ObjPos{}
	prop := r.u32()
	o.TreatAsChar = prop&1 != 0
	o.AffectLine = prop&4 != 0
	switch (prop >> 3) & 3 {
	case 0:
		o.VertRel = doc.RelPaper
	case 1:
		o.VertRel = doc.RelPage
	default:
		o.VertRel = doc.RelPara
	}
	o.VertAlign = int((prop >> 5) & 7)
	switch (prop >> 8) & 3 {
	case 0:
		o.HorzRel = doc.RelPaper
	case 1:
		o.HorzRel = doc.RelPage
	case 2:
		o.HorzRel = doc.RelColumn
	default:
		o.HorzRel = doc.RelPara
	}
	o.HorzAlign = int((prop >> 10) & 7)
	o.FlowWithText = prop&(1<<13) != 0
	o.AllowOverlap = prop&(1<<14) != 0
	o.Wrap = int((prop >> 21) & 7)
	o.VertOffset = r.i32()
	o.HorzOffset = r.i32()
	o.Width = r.i32()
	o.Height = r.i32()
	o.ZOrder = r.i32()
	for i := 0; i < 4; i++ {
		o.OutMargin[i] = int32(r.u16())
	}
	return o
}

func (s *secParser) parseCaption(lr record, end int) *doc.Caption {
	lh := newRd(lr.data)
	lh.i32()
	lh.u32()
	cp := lh.u32()
	c := &doc.Caption{Side: int(cp & 3)}
	c.Width = lh.i32()
	c.Gap = int32(lh.u16())
	s.i++
	c.Paras = s.parseParaList(lr.level, -1, end)
	return c
}

func (s *secParser) parseTable(r *rd, start, end int) doc.Control {
	t := &doc.Table{Obj: parseObjPos(r)}
	lv := s.recs[start].level + 1
	s.i = start + 1
	gotTable := false
	for s.i < end {
		rec := s.recs[s.i]
		if rec.level != lv {
			s.i++
			continue
		}
		switch {
		case rec.tag == tagTable:
			tr := newRd(rec.data)
			prop := tr.u32()
			t.PageBreak = int(prop & 3)
			t.RepeatHeader = prop&4 != 0
			t.Rows = int(tr.u16())
			t.Cols = int(tr.u16())
			t.CellSpacing = int32(tr.u16())
			for q := 0; q < 4; q++ {
				t.Padding[q] = int32(tr.u16())
			}
			for q := 0; q < t.Rows; q++ {
				t.RowCellCount = append(t.RowCellCount, int(tr.u16()))
			}
			t.BorderFillID = int(tr.u16())
			gotTable = true
			s.i++
		case rec.tag == tagListHeader && !gotTable:
			t.Caption = s.parseCaption(rec, end)
		case rec.tag == tagListHeader:
			lh := newRd(rec.data)
			cnt := int(lh.i32())
			prop := lh.u32()
			c := &doc.Cell{}
			c.VAlign = int((prop >> 5) & 3)
			c.Col = int(lh.u16())
			c.Row = int(lh.u16())
			c.ColSpan = int(lh.u16())
			c.RowSpan = int(lh.u16())
			c.Width = lh.i32()
			c.Height = lh.i32()
			for q := 0; q < 4; q++ {
				c.Margin[q] = int32(lh.u16())
			}
			c.BorderFillID = int(lh.u16())
			if c.ColSpan < 1 {
				c.ColSpan = 1
			}
			if c.RowSpan < 1 {
				c.RowSpan = 1
			}
			s.i++
			if cnt < 0 || cnt > 100000 {
				cnt = -1
			}
			c.Paras = s.parseParaList(lv, cnt, end)
			t.Cells = append(t.Cells, c)
		default:
			s.i++
		}
	}
	return t
}

// 그리기 개체 (그림/사각형/선/묶음 등)
func (s *secParser) parseGso(r *rd, start, end int) doc.Control {
	obj := parseObjPos(r)
	lv := s.recs[start].level + 1
	var caption *doc.Caption
	s.i = start + 1
	for s.i < end {
		rec := s.recs[s.i]
		if rec.level == lv && rec.tag == tagListHeader {
			caption = s.parseCaption(rec, end)
			continue
		}
		if rec.level == lv && rec.tag == tagShapeComponent {
			sc := s.parseShapeComponent(s.i, true)
			if sc == nil {
				return &doc.Unknown{ID: "gso"}
			}
			if sc.Picture != nil {
				pic := sc.Picture
				pic.Obj = obj
				pic.Caption = caption
				return pic
			}
			if sc.Shape != nil {
				sh := sc.Shape
				sh.Obj = obj
				sh.Caption = caption
				// 개체 좌표계(원래 크기) → 실제 크기 비율
				return sh
			}
			return &doc.Unknown{ID: "gso"}
		}
		s.i++
	}
	return &doc.Unknown{ID: "gso"}
}

type shapeComp struct {
	id         uint32
	x, y       int32
	initW      int32
	initH      int32
	curW, curH int32
	matrix     [6]float64 // 개체 좌표 → 부모 좌표
	line       doc.BorderLine
	fill       doc.Color
}

// parseShapeComponent 는 SHAPE_COMPONENT 레코드와 그 하위를 읽어 ShapeChild 를 만든다.
// 결과 좌표(X,Y,W,H)는 부모(묶음) 좌표계 기준이다.
func (s *secParser) parseShapeComponent(idx int, top bool) *doc.ShapeChild {
	rec := s.recs[idx]
	end := s.end(idx)
	r := newRd(rec.data)
	sc := shapeComp{fill: doc.NoColor}
	sc.id = r.u32()
	if top {
		r.u32() // 두번째 id
	}
	sc.x = r.i32()
	sc.y = r.i32()
	r.u16() // group level
	r.u16() // local version
	sc.initW = r.i32()
	sc.initH = r.i32()
	sc.curW = r.i32()
	sc.curH = r.i32()
	r.u32() // flip 속성
	r.u16() // 회전각
	r.i32()
	r.i32()
	nm := int(r.u16())
	readM := func() [6]float64 {
		var m [6]float64
		for k := 0; k < 6; k++ {
			if r.left() < 8 {
				r.err = true
				return m
			}
			m[k] = math.Float64frombits(binary.LittleEndian.Uint64(r.b[r.off:]))
			r.off += 8
		}
		return m
	}
	m := readM()
	for k := 0; k < nm && !r.err; k++ {
		sm := readM()
		rm := readM()
		m = mulM(mulM(m, sm), rm)
	}
	sc.matrix = m
	if sc.id != idCon && r.left() >= 13 {
		sc.line.Color = colorRef(r.u32())
		sc.line.Width = r.i32()
		lp := r.u32()
		r.u8()
		sc.line.Type = int(lp & 0x3F) // 선 종류 (0 없음, 1 실선 ... hwplib LineType 과 동일)
		if r.left() >= 4 {
			var pat doc.Color
			var pt int
			var g *doc.Gradient
			var img string
			parseFill(r, &sc.fill, &pat, &pt, &g, &img)
		}
	}

	child := &doc.ShapeChild{}
	// 개체 좌표 (0,0)-(initW,initH) 를 변환한 경계 상자
	child.X, child.Y, child.W, child.H = bbox(sc.matrix, sc.initW, sc.initH)
	if child.W <= 0 || child.H <= 0 {
		child.X, child.Y, child.W, child.H = sc.x, sc.y, sc.curW, sc.curH
	}

	lv := rec.level + 1
	switch sc.id {
	case idPic:
		pic := &doc.Picture{}
		for k := idx + 1; k < end; k++ {
			if s.recs[k].level == lv && s.recs[k].tag == tagShapePicture {
				pr := newRd(s.recs[k].data)
				bc := pr.u32()
				bw := pr.i32()
				bp := pr.u32()
				pic.Border = doc.BorderLine{Color: colorRef(bc), Width: bw, Type: int(bp & 0x3F)}
				if bw <= 0 {
					pic.Border.Type = 0
				}
				pr.skip(32) // 이미지 좌표
				for q := 0; q < 4; q++ {
					pic.Crop[q] = pr.i32()
				}
				pr.skip(8) // 안쪽 여백
				pr.i8()
				pr.i8()
				pr.u8()
				binID := pr.u16()
				pic.BinRef = fmt.Sprint(binID)
				// 끝부분의 원본 크기
				if pr.left() >= 9 {
					pr.u8()  // 테두리 투명도
					pr.u32() // instance id
				}
				pic.ImgW, pic.ImgH = 0, 0
			}
		}
		child.Picture = pic
	case idCon:
		sh := &doc.Shape{Kind: doc.ShapeContainer, Line: doc.BorderLine{}, Fill: doc.NoColor, OrigW: child.W, OrigH: child.H}
		for k := idx + 1; k < end; {
			cr := s.recs[k]
			if cr.level == lv && cr.tag == tagShapeComponent {
				ch := s.parseShapeComponent(k, false)
				if ch != nil {
					sh.Children = append(sh.Children, ch)
				}
				k = s.end(k)
				continue
			}
			k++
		}
		child.Shape = sh
	default:
		sh := &doc.Shape{Kind: doc.ShapeOther, Line: sc.line, Fill: sc.fill}
		switch sc.id {
		case idRec:
			sh.Kind = doc.ShapeRect
		case idEll:
			sh.Kind = doc.ShapeEllipse
		case idLin:
			sh.Kind = doc.ShapeLine
		case idPol:
			sh.Kind = doc.ShapePolygon
		case idArc:
			sh.Kind = doc.ShapeArc
		case idCur:
			sh.Kind = doc.ShapeCurve
		}
		for k := idx + 1; k < end; {
			cr := s.recs[k]
			if cr.level != lv {
				k++
				continue
			}
			rr := newRd(cr.data)
			switch cr.tag {
			case tagListHeader: // 글상자
				rr.i32()
				prop := rr.u32()
				sh.TextVAlign = int((prop >> 5) & 3)
				for q := 0; q < 4; q++ {
					sh.TextMargin[q] = int32(rr.u16())
				}
				s.i = k + 1
				sh.Paras = s.parseParaList(cr.level, -1, end)
				k = s.i
				continue
			case tagShapeRectangle:
				sh.Radius = int(rr.u8())
			case tagShapeLine:
				x1, y1, x2, y2 := rr.i32(), rr.i32(), rr.i32(), rr.i32()
				sh.Points = [][2]int32{{x1, y1}, {x2, y2}}
			case tagShapePolygon, tagShapeCurve:
				n := int(rr.i32())
				for q := 0; q < n && rr.left() >= 8; q++ {
					x := rr.i32()
					y := rr.i32()
					sh.Points = append(sh.Points, [2]int32{x, y})
				}
			}
			k++
		}
		// 점 좌표를 개체 좌표 → 원래 크기 기준으로 유지 (렌더러에서 initW/H 로 비율 변환)
		if sc.initW > 0 && sc.initH > 0 {
			sh.Points = scalePts(sh.Points, sc.matrix)
			// 부모 좌표 → 개체 경계 상자 내부 좌표
			for q := range sh.Points {
				sh.Points[q][0] -= child.X
				sh.Points[q][1] -= child.Y
			}
		}
		sh.OrigW, sh.OrigH = child.W, child.H
		child.Shape = sh
	}
	return child
}

func mulM(a, b [6]float64) [6]float64 {
	// [a0 a1 a2; a3 a4 a5; 0 0 1] x [b0 b1 b2; b3 b4 b5; 0 0 1]
	return [6]float64{
		a[0]*b[0] + a[1]*b[3], a[0]*b[1] + a[1]*b[4], a[0]*b[2] + a[1]*b[5] + a[2],
		a[3]*b[0] + a[4]*b[3], a[3]*b[1] + a[4]*b[4], a[3]*b[2] + a[4]*b[5] + a[5],
	}
}

func applyM(m [6]float64, x, y float64) (float64, float64) {
	return m[0]*x + m[1]*y + m[2], m[3]*x + m[4]*y + m[5]
}

func bbox(m [6]float64, w, h int32) (x, y, bw, bh int32) {
	if m[0] == 0 && m[1] == 0 && m[3] == 0 && m[4] == 0 {
		return 0, 0, 0, 0
	}
	pts := [4][2]float64{{0, 0}, {float64(w), 0}, {0, float64(h)}, {float64(w), float64(h)}}
	minx, miny := math.Inf(1), math.Inf(1)
	maxx, maxy := math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		px, py := applyM(m, p[0], p[1])
		minx = math.Min(minx, px)
		miny = math.Min(miny, py)
		maxx = math.Max(maxx, px)
		maxy = math.Max(maxy, py)
	}
	return int32(math.Round(minx)), int32(math.Round(miny)), int32(math.Round(maxx - minx)), int32(math.Round(maxy - miny))
}

func scalePts(pts [][2]int32, m [6]float64) [][2]int32 {
	out := make([][2]int32, len(pts))
	for i, p := range pts {
		x, y := applyM(m, float64(p[0]), float64(p[1]))
		out[i] = [2]int32{int32(math.Round(x)), int32(math.Round(y))}
	}
	return out
}
