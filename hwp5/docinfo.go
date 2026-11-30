package hwp5

import (
	"fmt"

	"hwpviewer/doc"
)

func colorRef(v uint32) doc.Color { return doc.Color(v) }

func (p *parser) parseDocInfo(recs []record) {
	d := p.doc
	var counts [18]int32
	var faceRecs [][]string // 순서대로 받은 글꼴 이름
	var faces []string
	binIndex := 0
	for _, rec := range recs {
		r := newRd(rec.data)
		switch rec.tag {
		case tagIDMappings:
			for i := 0; i < len(counts) && r.left() >= 4; i++ {
				counts[i] = r.i32()
			}
		case tagBinData:
			binIndex++
			prop := r.u16()
			typ := prop & 0xF
			comp := (prop >> 4) & 0x3
			if typ == 1 || typ == 2 { // embedding, storage
				id := r.u16()
				ext := r.str()
				p.binItems = append(p.binItems, binItem{index: binIndex, id: id, ext: ext, comp: comp, typ: typ})
			}
		case tagFaceName:
			_ = r.u8()
			faces = append(faces, r.str())
		case tagBorderFill:
			d.BorderFills = append(d.BorderFills, parseBorderFill(r))
		case tagCharShape:
			d.CharShapes = append(d.CharShapes, p.parseCharShape(r))
		case tagParaShape:
			d.ParaShapes = append(d.ParaShapes, p.parseParaShape(r))
		case tagTabDef:
			td := doc.TabDef{}
			prop := r.u32()
			td.AutoLeft = prop&1 != 0
			td.AutoRight = prop&2 != 0
			n := int(r.i32())
			for i := 0; i < n && r.left() >= 8; i++ {
				ts := doc.TabStop{Pos: r.i32() / 2} // 2배 값으로 저장됨
				ts.Kind = int(r.u8())
				ts.Leader = int(r.u8())
				r.skip(2)
				td.Tabs = append(td.Tabs, ts)
			}
			d.TabDefs = append(d.TabDefs, td)
		case tagNumbering:
			d.Numberings = append(d.Numberings, p.parseNumbering(r))
		case tagBullet:
			b := doc.Bullet{}
			r.skip(12) // 문단 머리 정보
			c := r.u16()
			b.Char = rune(c)
			d.Bullets = append(d.Bullets, b)
		}
	}
	_ = faceRecs
	// 글꼴: ID_MAPPINGS 의 언어별 개수로 나눈다.
	off := 0
	for lang := 0; lang < doc.LangCount; lang++ {
		n := int(counts[1+lang])
		if n < 0 {
			n = 0
		}
		if off+n > len(faces) {
			n = len(faces) - off
		}
		if n > 0 {
			d.FaceNames[lang] = faces[off : off+n]
		}
		off += n
	}
	if len(faces) > 0 && off == 0 {
		// ID_MAPPINGS 가 없을 때
		for lang := 0; lang < doc.LangCount; lang++ {
			d.FaceNames[lang] = faces
		}
	}
	if len(d.CharShapes) == 0 {
		d.Warnings = append(d.Warnings, "글자 모양이 없습니다")
	}
	_ = fmt.Sprint()
}

func parseBorderLine(r *rd) doc.BorderLine {
	t := int(r.u8())
	w := int(r.u8())
	c := r.u32()
	bl := doc.BorderLine{Type: t, Color: colorRef(c)}
	if w >= 0 && w < len(doc.BorderWidthMM) {
		bl.Width = doc.MMToHU(doc.BorderWidthMM[w])
	}
	return bl
}

func parseBorderFill(r *rd) *doc.BorderFill {
	bf := &doc.BorderFill{FillColor: doc.NoColor, PatColor: doc.NoColor}
	bf.DiagFlags = r.u16()
	for i := 0; i < 4; i++ {
		bf.Border[i] = parseBorderLine(r)
	}
	bf.Diagonal = parseBorderLine(r)
	if r.left() >= 4 {
		parseFill(r, &bf.FillColor, &bf.PatColor, &bf.PatType, &bf.Gradient, &bf.ImageRef)
	}
	return bf
}

// parseFill 은 채우기 정보를 읽는다.
func parseFill(r *rd, fill, pat *doc.Color, patType *int, grad **doc.Gradient, img *string) {
	typ := r.u32()
	if typ&1 != 0 { // 단색(패턴) 채우기
		*fill = colorRef(r.u32())
		*pat = colorRef(r.u32())
		*patType = int(r.i32())
	}
	if typ&4 != 0 { // 그러데이션
		g := &doc.Gradient{}
		g.Type = int(r.i8())
		g.Angle = int(r.u32())
		r.u32() // center x
		r.u32() // center y
		r.u32() // 번짐 정도
		n := int(r.u32())
		if n > 2 {
			r.skip(4 * n) // 변화 지점
		}
		for i := 0; i < n && i < 64; i++ {
			g.Colors = append(g.Colors, colorRef(r.u32()))
		}
		*grad = g
	}
	if typ&2 != 0 { // 이미지
		r.u8() // 채우기 유형
		r.i8()
		r.i8()
		r.u8()
		id := r.u16()
		*img = fmt.Sprint(id)
	}
}

func (p *parser) parseCharShape(r *rd) doc.CharShape {
	cs := doc.CharShape{}
	for i := 0; i < 7; i++ {
		cs.FaceID[i] = r.u16()
	}
	for i := 0; i < 7; i++ {
		cs.Ratio[i] = r.u8()
	}
	for i := 0; i < 7; i++ {
		cs.Spacing[i] = r.i8()
	}
	for i := 0; i < 7; i++ {
		cs.RelSize[i] = r.u8()
	}
	for i := 0; i < 7; i++ {
		cs.Offset[i] = r.i8()
	}
	cs.BaseSize = r.i32()
	prop := r.u32()
	cs.Italic = prop&1 != 0
	cs.Bold = prop&2 != 0
	switch (prop >> 2) & 3 {
	case 1:
		cs.Underline = doc.UnderlineBottom
	case 2:
		cs.Underline = doc.UnderlineCenter
	case 3:
		cs.Underline = doc.UnderlineTop
	}
	cs.UnderShape = uint8((prop >> 4) & 0xF)
	cs.Outline = (prop>>8)&7 != 0
	cs.Shadow = (prop>>11)&3 != 0
	cs.Emboss = prop&(1<<13) != 0
	cs.Engrave = prop&(1<<14) != 0
	cs.Superscript = prop&(1<<15) != 0
	cs.Subscript = prop&(1<<16) != 0
	cs.Strike = (prop>>18)&7 != 0
	cs.StrikeShape = uint8((prop >> 26) & 0xF)
	r.i8()
	r.i8()
	cs.Color = colorRef(r.u32())
	cs.UnderColor = colorRef(r.u32())
	cs.ShadeColor = colorRef(r.u32())
	r.u32() // shadow color
	cs.StrikeColor = cs.Color
	if r.left() >= 2 {
		cs.BorderFillID = r.u16()
	}
	if r.left() >= 4 {
		cs.StrikeColor = colorRef(r.u32())
	}
	if cs.Underline == doc.UnderlineCenter {
		// HWP 는 '가운데 밑줄' 을 취소선으로 표현
		cs.Strike = true
		cs.Underline = doc.UnderlineNone
	}
	for i := 0; i < 7; i++ {
		if cs.Ratio[i] == 0 {
			cs.Ratio[i] = 100
		}
		if cs.RelSize[i] == 0 {
			cs.RelSize[i] = 100
		}
	}
	if cs.BaseSize <= 0 {
		cs.BaseSize = 1000
	}
	return cs
}

func (p *parser) parseParaShape(r *rd) doc.ParaShape {
	ps := doc.ParaShape{}
	p1 := r.u32()
	ps.LineSpacingType = int(p1 & 3)
	ps.Align = int((p1 >> 2) & 7)
	ps.BreakLatinWord = (p1>>5)&3 != 2  // 0 단어, 1 하이픈, 2 글자
	ps.BreakHangulWord = (p1>>7)&1 == 0 // 0 어절, 1 글자
	ps.WidowOrphan = p1&(1<<16) != 0
	ps.KeepWithNext = p1&(1<<17) != 0
	ps.KeepLines = p1&(1<<18) != 0
	ps.PageBreakBefore = p1&(1<<19) != 0
	ps.HeadType = int((p1 >> 23) & 3)
	ps.HeadLevel = int((p1 >> 25) & 7)
	ps.BorderConnect = p1&(1<<28) != 0
	// 문단 여백/간격은 2배 값으로 저장되어 있다 (HWPX hp:default 와 동일)
	ps.LeftMargin = r.i32() / 2
	ps.RightMargin = r.i32() / 2
	ps.Indent = r.i32() / 2
	ps.SpaceBefore = r.i32() / 2
	ps.SpaceAfter = r.i32() / 2
	ps.LineSpacing = r.i32()
	ps.TabDefID = int(r.u16())
	ps.HeadID = int(r.u16())
	ps.BorderFillID = int(r.u16())
	for i := 0; i < 4; i++ {
		ps.BorderOffset[i] = int32(r.i16())
	}
	if r.left() >= 4 {
		r.u32() // 속성2
	}
	if r.left() >= 8 {
		p3 := r.u32()
		ls := r.u32()
		if p.version >= 0x05000205 {
			ps.LineSpacingType = int(p3 & 0x1F)
			ps.LineSpacing = int32(ls)
		}
	}
	if ps.LineSpacingType == doc.LineSpacingPercent && ps.LineSpacing <= 0 {
		ps.LineSpacing = 160
	}
	if ps.LineSpacingType != doc.LineSpacingPercent {
		// 고정값/최소/여백만: HWPUNIT (2배 저장 아님) - 단, 구버전 줄간격(속성1)은 2배 값
		if p.version < 0x05000205 {
			ps.LineSpacing /= 2
		}
	}
	return ps
}

func (p *parser) parseNumbering(r *rd) doc.Numbering {
	n := doc.Numbering{}
	for lv := 0; lv < 7; lv++ {
		prop := r.u32()
		r.u16()
		r.u16()
		r.u32()
		n.Types[lv] = int((prop >> 5) & 0xF)
		n.Formats[lv] = r.str()
	}
	n.Start = int(r.u16())
	for lv := 0; lv < 7; lv++ {
		n.Starts[lv] = 1
	}
	if r.left() >= 28 {
		for lv := 0; lv < 7; lv++ {
			n.Starts[lv] = int(r.u32())
		}
	}
	return n
}
