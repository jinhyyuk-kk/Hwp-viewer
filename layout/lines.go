package layout

import (
	"hwpviewer/doc"
)

type lineBox struct {
	start, end int
	y          int32 // 줄 위 (흐름 원점 기준)
	height     int32 // 줄 높이
	textH      int32
	baseline   int32 // 줄 위 → 기준선
	spacing    int32 // 줄 아래 간격
	x, width   int32 // 단(상자) 왼쪽 기준
	first      bool
	last       bool
	hardBreak  bool // 줄 끝이 강제 줄바꿈
}

// computeLines 는 줄 정보가 없는 문단을 width 폭으로 줄 나눔한다. (y 는 문단 시작 0 기준)
func (e *engine) computeLines(p *doc.Para, ps *doc.ParaShape, width int32, head []glyph) []lineBox {
	// 강제 줄바꿈으로 구간 나누기
	text := p.Text
	var lines []lineBox
	segStart := 0
	var y int32
	firstLine := true
	headW := int32(0)
	for _, g := range head {
		headW += g.w
	}
	emit := func(s, end int, hard bool, last bool) {
		gs := e.buildGlyphs(p, s, end, nil)
		pos := 0
		for {
			left := ps.LeftMargin
			avail := width - ps.LeftMargin - ps.RightMargin
			if firstLine && ps.Indent > 0 {
				left += ps.Indent
				avail -= ps.Indent
			} else if !firstLine && ps.Indent < 0 {
				left -= ps.Indent
				avail += ps.Indent
			}
			limit := avail
			if firstLine {
				limit -= headW
			}
			if limit < 500 {
				limit = 500
			}
			// 줄 끝 찾기
			var w int32
			brk := -1
			i := pos
			for ; i < len(gs); i++ {
				g := gs[i]
				if g.kind == gTab {
					w = nextTab(e, ps, w+headWIf(firstLine, headW)) - headWIf(firstLine, headW)
				} else {
					w += g.w
				}
				if w > limit && g.kind != gSpace && i > pos {
					break
				}
				if g.brkOK {
					brk = i
				}
			}
			endIdx := len(gs)
			if i < len(gs) {
				if brk >= pos {
					endIdx = brk + 1
				} else {
					endIdx = i
				}
				// 뒤따르는 공백은 이 줄에 포함
				for endIdx < len(gs) && gs[endIdx].kind == gSpace {
					endIdx++
				}
			}
			lb := lineBox{x: left, width: avail, first: firstLine}
			lb.start = s
			if pos < len(gs) {
				lb.start = gs[pos].pos
				if pos == 0 {
					lb.start = s
				}
			}
			if endIdx < len(gs) {
				lb.end = gs[endIdx].pos
			} else {
				lb.end = end
			}
			e.lineMetrics(p, ps, gs[pos:endIdx], &lb, s)
			lb.y = y
			y += lb.height + lb.spacing
			lines = append(lines, lb)
			firstLine = false
			pos = endIdx
			if pos >= len(gs) {
				break
			}
		}
		if len(lines) > 0 {
			lines[len(lines)-1].hardBreak = hard
		}
	}
	for i := 0; i < len(text); i++ {
		if text[i] == doc.ChLineBreak {
			emit(segStart, i+1, true, false)
			segStart = i + 1
		}
	}
	emit(segStart, len(text), false, true)
	if len(lines) > 0 {
		lines[len(lines)-1].last = true
	}
	return lines
}

func headWIf(first bool, w int32) int32 {
	if first {
		return w
	}
	return 0
}

// lineMetrics 는 줄 높이/기준선을 문단 모양 줄 간격으로 계산한다.
func (e *engine) lineMetrics(p *doc.Para, ps *doc.ParaShape, gs []glyph, lb *lineBox, s int) {
	var textH, objH int32
	for _, g := range gs {
		if g.kind == gObj {
			if g.objH > objH {
				objH = g.objH
			}
			continue
		}
		lang := g.lang
		f, _ := e.fontFor(g.shape, lang)
		if f.Size > textH {
			textH = f.Size
		}
	}
	if textH == 0 {
		f, _ := e.fontFor(p.ShapeAt(s), doc.LangHangul)
		textH = f.Size
	}
	h := textH
	if objH > h {
		h = objH
	}
	var spacing int32
	switch ps.LineSpacingType {
	case doc.LineSpacingFixed:
		spacing = ps.LineSpacing - h
		if spacing < 0 && objH == 0 {
			spacing = ps.LineSpacing - h
		}
	case doc.LineSpacingBetween:
		spacing = ps.LineSpacing
	case doc.LineSpacingAtLeast:
		if ps.LineSpacing > h {
			spacing = ps.LineSpacing - h
		}
	default:
		pct := ps.LineSpacing
		if pct <= 0 {
			pct = 160
		}
		spacing = textH * (pct - 100) / 100
	}
	lb.height = h
	lb.textH = textH
	if objH > textH {
		lb.baseline = h - textH*15/100
	} else {
		lb.baseline = h * 85 / 100
	}
	lb.spacing = spacing
}

func nextTab(e *engine, ps *doc.ParaShape, x int32) int32 {
	if ps.TabDefID >= 0 && ps.TabDefID < len(e.d.TabDefs) {
		for _, t := range e.d.TabDefs[ps.TabDefID].Tabs {
			if t.Pos > x+10 {
				return t.Pos
			}
		}
	}
	step := e.sec.TabStop
	if step <= 0 {
		step = 8000
	}
	return (x/step + 1) * step
}

func tabStopAt(e *engine, ps *doc.ParaShape, x int32) (doc.TabStop, bool) {
	if ps.TabDefID >= 0 && ps.TabDefID < len(e.d.TabDefs) {
		for _, t := range e.d.TabDefs[ps.TabDefID].Tabs {
			if t.Pos > x+10 {
				return t, true
			}
		}
	}
	step := e.sec.TabStop
	if step <= 0 {
		step = 8000
	}
	return doc.TabStop{Pos: (x/step + 1) * step}, false
}

// drawLine 은 한 줄을 그린다. ox, oy 는 흐름 원점(단 왼쪽, 본문/상자 위). 글자처럼 취급 개체 목록을 돌려준다.
func (e *engine) drawLine(p *doc.Para, ps *doc.ParaShape, lb lineBox, ox, oy int32, head []glyph, items *[]Item) []placed {
	gs := make([]glyph, 0, len(head)+lb.end-lb.start)
	gs = append(gs, head...)
	gs = e.buildGlyphs(p, lb.start, lb.end, gs)
	if len(gs) == 0 {
		return nil
	}
	// 탭 처리: 탭 폭 결정 (왼쪽 기준 위치)
	var x int32
	for i := range gs {
		g := &gs[i]
		if g.kind == gTab {
			ts, _ := tabStopAt(e, ps, x+lb.x-ps.LeftMargin)
			target := ts.Pos - (lb.x - ps.LeftMargin)
			if ts.Kind == 1 || ts.Kind == 2 { // 오른쪽/가운데 탭: 다음 탭/줄끝까지 폭
				var segW int32
				for j := i + 1; j < len(gs) && gs[j].kind != gTab; j++ {
					segW += gs[j].w
				}
				if ts.Kind == 1 {
					target -= segW
				} else {
					target -= segW / 2
				}
			}
			if target > lb.width && lb.width > 0 {
				target = lb.width
				if ts.Kind == 1 {
					var segW int32
					for j := i + 1; j < len(gs) && gs[j].kind != gTab; j++ {
						segW += gs[j].w
					}
					target = lb.width - segW
				}
			}
			if target < x {
				target = x
			}
			g.w = target - x
			g.lang = ts.Leader
		}
		x += g.w
	}
	// 자연 폭 (끝 공백 제외)
	n := len(gs)
	trail := n
	for trail > 0 && gs[trail-1].kind == gSpace {
		trail--
	}
	var natural int32
	for i := 0; i < trail; i++ {
		natural += gs[i].w
	}
	avail := lb.width
	offset := int32(0)
	align := ps.Align
	lastLine := lb.last || lb.hardBreak || endsWithBreak(p, lb.end)
	if natural > avail && avail > 0 {
		// 넘치면 글자 폭을 줄여 맞춘다 (대체 글꼴 차이 보정)
		var shrinkable int32
		for i := 0; i < trail; i++ {
			if gs[i].kind == gChar || gs[i].kind == gSpace {
				shrinkable += gs[i].w
			}
		}
		over := natural - avail
		if shrinkable > over {
			acc := int32(0)
			done := int32(0)
			for i := 0; i < trail; i++ {
				if gs[i].kind == gChar || gs[i].kind == gSpace {
					acc += gs[i].w
					target := int32(int64(over) * int64(acc) / int64(shrinkable))
					gs[i].w -= target - done
					done = target
				}
			}
			natural = avail
		}
	} else if avail > natural {
		extra := avail - natural
		switch {
		case align == doc.AlignRight:
			offset = extra
		case align == doc.AlignCenter:
			offset = extra / 2
		case (align == doc.AlignJustify && !lastLine) || align == doc.AlignDivide:
			spread(gs[:trail], extra, false)
		case align == doc.AlignDistribute:
			spread(gs[:trail], extra, true)
		}
	}
	// 그리기
	baseY := oy + lb.y + lb.baseline
	cx := ox + lb.x + offset
	var objs []placed
	i := 0
	for i < n {
		g := gs[i]
		switch g.kind {
		case gObj:
			ob := objOf(g.ctrl)
			ox2 := cx + ob.OutMargin[0]
			total := g.objH
			var top int32
			if total >= lb.textH*9/10 && total >= lb.height-lb.textH {
				top = oy + lb.y + ob.OutMargin[2]
			} else {
				top = baseY - total + ob.OutMargin[2]
			}
			objs = append(objs, placed{ctrl: g.ctrl, x: ox2, y: top})
			cx += g.w
			i++
			continue
		case gTab:
			if g.lang > 0 && g.w > 0 { // 채움선
				*items = append(*items, &Line{X1: cx, Y1: baseY - 50, X2: cx + g.w, Y2: baseY - 50, Width: 20, Color: 0, Style: 3})
			}
			cx += g.w
			i++
			continue
		case gZero:
			cx += g.w
			i++
			continue
		}
		// 같은 글자모양/언어 연속 구간 → Text
		j := i
		for j < n && (gs[j].kind == gChar || gs[j].kind == gSpace) && gs[j].shape == g.shape && gs[j].lang == g.lang {
			j++
		}
		if j == i {
			j = i + 1
		}
		f, _ := e.fontFor(g.shape, g.lang)
		cs := e.d.CharShape(g.shape)
		t := &Text{X: cx, Y: baseY, Font: f, Color: cs.Color}
		if cs.Superscript {
			t.Y -= f.Size * 6 / 10
		} else if cs.Subscript {
			t.Y += f.Size * 2 / 10
		}
		if off := cs.Offset[g.lang]; off != 0 {
			t.Y += f.Size * int32(off) / 100
		}
		var runW int32
		allSpace := true
		for k := i; k < j; k++ {
			h := gs[k]
			if h.kind != gSpace {
				allSpace = false
			}
			t.Text = append(t.Text, h.ch)
			if h.n == 2 {
				t.Text = append(t.Text, h.lo)
				t.Dx = append(t.Dx, 0, h.w)
			} else {
				t.Dx = append(t.Dx, h.w)
			}
			runW += h.w
		}
		if !cs.ShadeColor.IsNone() && cs.ShadeColor != 0xFFFFFF {
			*items = append(*items, &Rect{X: cx, Y: oy + lb.y, W: runW, H: lb.height, Fill: cs.ShadeColor})
		}
		if !allSpace {
			*items = append(*items, t)
		}
		lw := f.Size / 15
		if lw < 14 {
			lw = 14
		}
		if cs.Underline == doc.UnderlineBottom {
			uy := baseY + f.Size/10
			*items = append(*items, &Line{X1: cx, Y1: uy, X2: cx + runW, Y2: uy, Width: lw, Color: pickColor(cs.UnderColor, cs.Color), Style: int(cs.UnderShape) + 1})
		} else if cs.Underline == doc.UnderlineTop {
			uy := baseY - f.Size*85/100
			*items = append(*items, &Line{X1: cx, Y1: uy, X2: cx + runW, Y2: uy, Width: lw, Color: pickColor(cs.UnderColor, cs.Color), Style: int(cs.UnderShape) + 1})
		}
		if cs.Strike {
			sy := baseY - f.Size*3/10
			*items = append(*items, &Line{X1: cx, Y1: sy, X2: cx + runW, Y2: sy, Width: lw, Color: pickColor(cs.StrikeColor, cs.Color), Style: int(cs.StrikeShape) + 1})
		}
		cx += runW
		i = j
	}
	return objs
}

func pickColor(c, def doc.Color) doc.Color {
	if c.IsNone() {
		return def
	}
	return c
}

func endsWithBreak(p *doc.Para, end int) bool {
	for i := end - 1; i >= 0 && i < len(p.Text); i-- {
		c := p.Text[i]
		if c == doc.ChLineBreak {
			return true
		}
		if c == doc.ChParaEnd {
			return true
		}
		return false
	}
	return false
}

// spread 는 남는 폭을 공백(또는 모든 글자 사이)에 나눈다.
func spread(gs []glyph, extra int32, all bool) {
	var idx []int
	for i := range gs {
		if all {
			if i < len(gs)-1 && gs[i].kind != gObj {
				idx = append(idx, i)
			}
		} else if gs[i].kind == gSpace {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return
	}
	n := int32(len(idx))
	for k, i := range idx {
		add := extra / n
		if int32(k) < extra%n {
			add++
		}
		gs[i].w += add
	}
}

func objOf(c doc.Control) doc.ObjPos {
	switch o := c.(type) {
	case *doc.Table:
		return o.Obj
	case *doc.Picture:
		return o.Obj
	case *doc.Shape:
		return o.Obj
	case *doc.Equation:
		return o.Obj
	}
	return doc.ObjPos{}
}

// ------------------------------------------------------------ 상자(셀/글상자/머리말) 안의 문단

// layoutBox 는 쪽 나눔 없이 문단 목록을 (x, y) 에서 폭 w 로 그린다. 높이를 돌려준다.
func (e *engine) layoutBox(items *[]Item, paras []*doc.Para, x, y, w int32) int32 {
	var cur int32
	var bottom int32
	for _, p := range paras {
		ps := e.d.ParaShape(p.ParaShape)
		head := e.paraHead(p, ps)
		var lines []lineBox
		if len(p.LineSegs) > 0 {
			var base, prevBot int32
			for i, seg := range p.LineSegs {
				// 쪽을 넘어 나뉜 셀은 이어지는 부분의 줄 위치가 0부터 다시 시작한다
				if i > 0 && seg.VertPos+base < prevBot-10 {
					base = prevBot - seg.VertPos
				}
				prevBot = seg.VertPos + base + seg.LineHeight + seg.Spacing
				lb := lineBox{start: seg.TextPos, y: seg.VertPos + base, height: seg.LineHeight, textH: seg.TextHeight,
					baseline: seg.Baseline, spacing: seg.Spacing, x: seg.HorzPos, width: seg.HorzSize, first: i == 0, last: i == len(p.LineSegs)-1}
				if i+1 < len(p.LineSegs) {
					lb.end = p.LineSegs[i+1].TextPos
				} else {
					lb.end = len(p.Text)
				}
				if lb.start > len(p.Text) {
					lb.start = len(p.Text)
				}
				if lb.end > len(p.Text) || lb.end < lb.start {
					lb.end = len(p.Text)
				}
				if lb.width <= 0 || lb.width > w*2 {
					lb.x = ps.LeftMargin
					lb.width = w - ps.LeftMargin - ps.RightMargin
				}
				if lb.x == ps.LeftMargin {
					if i == 0 && ps.Indent > 0 {
						lb.x += ps.Indent
						lb.width -= ps.Indent
					} else if i > 0 && ps.Indent < 0 {
						lb.x -= ps.Indent
						lb.width += ps.Indent
					}
				}
				lines = append(lines, lb)
			}
		} else {
			lines = e.computeLines(p, ps, w, head)
			off := cur + ps.SpaceBefore
			for i := range lines {
				lines[i].y += off
			}
		}
		for i, lb := range lines {
			var h []glyph
			if i == 0 {
				h = head
			}
			objs := e.drawLine(p, ps, lb, x, y, h, items)
			for _, o := range objs {
				e.drawObject(items, o.ctrl, o.x, o.y)
			}
			b := lb.y + lb.height
			if b > bottom {
				bottom = b
			}
			cur = lb.y + lb.height + lb.spacing
		}
		if len(p.LineSegs) == 0 {
			cur += ps.SpaceAfter
		}
		// 상자 안 떠 있는 개체: 상자 원점 기준
		paraTop := int32(0)
		if len(lines) > 0 {
			paraTop = lines[0].y
		}
		for _, c := range p.Controls {
			ob := objOf(c)
			if ob.TreatAsChar || ob.Width == 0 {
				continue
			}
			ox := x + ob.HorzOffset
			if ob.HorzAlign == 1 {
				ox = x + (w-ob.Width)/2 + ob.HorzOffset
			} else if ob.HorzAlign == 2 {
				ox = x + w - ob.Width - ob.HorzOffset
			}
			oy := y + paraTop + ob.VertOffset
			e.drawObject(items, c, ox, oy)
			if b := paraTop + ob.VertOffset + ob.Height; b > bottom && ob.Wrap == doc.WrapTopBottom {
				bottom = b
			}
		}
	}
	// 마지막 줄 아래 줄간격/문단 아래 간격은 높이에 넣지 않는다 (셀 세로 정렬과 맞춤)
	return bottom
}

// boxHeight 는 상자 내용 높이만 계산한다.
func (e *engine) boxHeight(paras []*doc.Para, w int32) int32 {
	if len(paras) == 0 {
		return 0
	}
	// 줄 정보가 있으면 빠르게
	allSeg := true
	var h int32
	for _, p := range paras {
		if len(p.LineSegs) == 0 {
			allSeg = false
			break
		}
		var base, prevBot, pb int32
		for i, seg := range p.LineSegs {
			if i > 0 && seg.VertPos+base < prevBot-10 {
				base = prevBot - seg.VertPos
			}
			prevBot = seg.VertPos + base + seg.LineHeight + seg.Spacing
			pb = seg.VertPos + base + seg.LineHeight
		}
		if pb > h {
			h = pb
		}
		for _, c := range p.Controls {
			if t, ok := c.(*doc.Table); ok && !t.Obj.TreatAsChar && t.Obj.Wrap == doc.WrapTopBottom {
				if b := p.LineSegs[0].VertPos + t.Obj.VertOffset + t.Obj.Height; b > h {
					h = b
				}
			}
		}
	}
	if allSeg {
		return h
	}
	saved := e.saveCounters()
	var dummy []Item
	h = e.layoutBox(&dummy, paras, 0, 0, w)
	e.restoreCounters(saved)
	return h
}

type counters struct {
	fn, tb, pic, eq int
	num             map[int][7]int
}

func (e *engine) saveCounters() counters {
	c := counters{fn: e.footnoteSeq, tb: e.tableSeq, pic: e.picSeq, eq: e.eqSeq, num: map[int][7]int{}}
	for k, v := range e.numCounters {
		c.num[k] = *v
	}
	return c
}

func (e *engine) restoreCounters(c counters) {
	e.footnoteSeq, e.tableSeq, e.picSeq, e.eqSeq = c.fn, c.tb, c.pic, c.eq
	for k := range e.numCounters {
		if v, ok := c.num[k]; ok {
			*e.numCounters[k] = v
		} else {
			delete(e.numCounters, k)
		}
	}
}
