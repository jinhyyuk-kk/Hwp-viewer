package layout

import (
	"strconv"
	"unicode/utf16"

	"hwpviewer/doc"
)

type engine struct {
	d         *doc.Document
	m         Measurer
	pages     []*Page
	fontCache map[int]cachedFont

	// 번호 상태
	footnoteSeq, tableSeq, picSeq, eqSeq int
	fnNums                               map[*doc.Footnote]int
	autoCache                            map[*doc.AutoNum]string
	fnCurrent                            int
	geomCache                            map[*doc.Table]tableGeom
	numCounters                          map[int]*[7]int
	lastNumID                            int

	// 구역 상태
	sec    *doc.Section
	secIdx int
	paperW int32
	paperH int32
	bodyX  int32
	bodyY  int32
	bodyW  int32
	bodyH  int32
	colX   []int32
	colW   []int32

	// 쪽 상태
	cur        *pageState
	pageNum    int
	headers    [3]*doc.HeaderFooter // 양쪽, 짝수, 홀수
	footers    [3]*doc.HeaderFooter
	pageNumPos *doc.PageNumPos
	secFirst   bool // 구역의 첫 쪽
}

type pageState struct {
	p          *Page
	bg, fg     []Item
	main       []Item
	col        int
	fresh      bool
	hide       doc.PageHide
	footnotes  []*doc.Footnote
	firstOfSec bool
	sec        *doc.Section
	bodyX      int32
}

// Layout 은 문서 전체를 쪽으로 나눈다.
func Layout(d *doc.Document, m Measurer) []*Page {
	e := &engine{d: d, m: m, fontCache: map[int]cachedFont{}, fnNums: map[*doc.Footnote]int{}, autoCache: map[*doc.AutoNum]string{}, geomCache: map[*doc.Table]tableGeom{}, numCounters: map[int]*[7]int{}}
	for i, s := range d.Sections {
		e.layoutSection(i, s)
	}
	if e.cur != nil {
		e.endPage()
	}
	// 전체 쪽수 표시
	total := strconv.Itoa(len(e.pages))
	for _, p := range e.pages {
		replaceMarker(p.Items, totalPageMarker, total)
	}
	return e.pages
}

func (e *engine) setupSection(s *doc.Section) {
	e.sec = s
	pd := s.Page
	e.paperW, e.paperH = pd.PaperSize()
	if e.paperW <= 0 || e.paperH <= 0 {
		pd = doc.DefaultPageDef()
		e.paperW, e.paperH = pd.PaperSize()
	}
	e.bodyX = pd.Left
	e.bodyY = pd.Top + pd.Header
	e.bodyW = e.paperW - pd.Left - pd.Right
	e.bodyH = e.paperH - pd.Top - pd.Bottom - pd.Header - pd.Footer
	switch pd.GutterType {
	case 0, 1:
		e.bodyX += pd.Gutter
		e.bodyW -= pd.Gutter
	case 2:
		e.bodyY += pd.Gutter
		e.bodyH -= pd.Gutter
	}
	if e.bodyW < 1000 {
		e.bodyW = 1000
	}
	if e.bodyH < 1000 {
		e.bodyH = 1000
	}
	e.setColumns(s.Columns)
}

func (e *engine) setColumns(cd doc.ColumnDef) {
	n := cd.Count
	if n < 1 {
		n = 1
	}
	e.colX = e.colX[:0]
	e.colW = e.colW[:0]
	if n > 1 && len(cd.Widths) == n {
		// 비율(합 32768) 또는 실제 값
		var sum int64
		for i := 0; i < n; i++ {
			sum += int64(cd.Widths[i])
			if i < n-1 {
				sum += int64(cd.Gaps[i])
			}
		}
		if sum <= 0 {
			sum = 1
		}
		x := int64(0)
		for i := 0; i < n; i++ {
			w := int64(cd.Widths[i]) * int64(e.bodyW) / sum
			e.colX = append(e.colX, int32(x))
			e.colW = append(e.colW, int32(w))
			x += w
			if i < n-1 {
				x += int64(cd.Gaps[i]) * int64(e.bodyW) / sum
			}
		}
		return
	}
	gap := cd.Gap
	w := (e.bodyW - gap*int32(n-1)) / int32(n)
	for i := 0; i < n; i++ {
		e.colX = append(e.colX, int32(i)*(w+gap))
		e.colW = append(e.colW, w)
	}
}

func (e *engine) newPage() {
	if e.cur != nil {
		e.endPage()
	}
	e.pageNum++
	p := &Page{W: e.paperW, H: e.paperH, Landscape: e.sec.Page.Landscape, Number: e.pageNum, Section: e.secIdx}
	e.cur = &pageState{p: p, fresh: true, firstOfSec: e.secFirst, sec: e.sec, bodyX: e.bodyX}
	e.secFirst = false
	// 맞쪽 제본: 짝수 쪽은 여백 반대
	if e.sec.Page.GutterType == 1 && e.pageNum%2 == 0 {
		e.cur.bodyX = e.sec.Page.Left
	}
}

func (e *engine) layoutSection(idx int, s *doc.Section) {
	e.secIdx = idx
	e.setupSection(s)
	e.secFirst = true
	if s.PageStartNum > 0 {
		e.pageNum = s.PageStartNum - 1
	} else if idx > 0 {
		next := e.pageNum + 1
		if (s.PageStartsOn == 2 && next%2 == 0) || (s.PageStartsOn == 1 && next%2 == 1) {
			e.pageNum++
		}
	}
	e.newPage()
	f := &flow{e: e}
	for i, p := range s.Paras {
		f.next = nil
		if i+1 < len(s.Paras) {
			f.next = s.Paras[i+1]
		}
		f.para(p)
	}
}

// ------------------------------------------------------------ 본문 흐름

type flow struct {
	e        *engine
	y        int32 // 현재 커서 (본문 위 기준)
	lastVert int32
	overflow bool // 표 나눔 등으로 쪽이 넘어갔음
	hasLine  bool
	next     *doc.Para // 다음 문단 (미리 보기)
}

func (f *flow) colLeft() int32 {
	e := f.e
	return e.cur.bodyX + e.colX[e.cur.col]
}

func (f *flow) colWidth() int32 { return f.e.colW[f.e.cur.col] }

// nextColumn 은 다음 단(없으면 다음 쪽)으로 넘어간다.
func (f *flow) nextColumn() {
	e := f.e
	if e.cur.col+1 < len(e.colX) {
		e.cur.col++
	} else {
		e.newPage()
	}
	f.y = 0
	f.lastVert = 0
}

func (f *flow) nextPage() {
	f.e.newPage()
	f.y = 0
	f.lastVert = 0
}

func (f *flow) para(p *doc.Para) {
	e := f.e
	ps := e.d.ParaShape(p.ParaShape)
	// 컨트롤: 머리말/꼬리말/쪽 번호 위치 등
	for _, c := range p.Controls {
		switch o := c.(type) {
		case *doc.HeaderFooter:
			idx := o.Apply
			if idx < 0 || idx > 2 {
				idx = 0
			}
			if o.IsFooter {
				e.footers[idx] = o
				if idx == 0 {
					e.footers[1], e.footers[2] = nil, nil
				}
			} else {
				e.headers[idx] = o
				if idx == 0 {
					e.headers[1], e.headers[2] = nil, nil
				}
			}
		case *doc.PageNumPos:
			e.pageNumPos = o
		case *doc.NewNum:
			if o.Kind == doc.AutoNumPage && o.Num > 0 {
				e.pageNum = o.Num
				e.cur.p.Number = o.Num
			}
		case *doc.PageHide:
			h := &e.cur.hide
			h.Header = h.Header || o.Header
			h.Footer = h.Footer || o.Footer
			h.PageNum = h.PageNum || o.PageNum
			h.Border = h.Border || o.Border
		case *doc.ColumnCtrl:
			// 단 정의 변경: 새 단 구성 (간단히 현재 쪽부터 적용)
			if len(e.colX) != o.Def.Count || o.Def.Count > 1 {
				e.setColumns(o.Def)
				if e.cur.col >= len(e.colX) {
					e.cur.col = 0
				}
			}
		}
	}
	head := e.paraHead(p, ps)

	if (p.PageBreak || ps.PageBreakBefore) && !e.cur.fresh {
		f.nextPage()
	} else if p.ColBreak && !e.cur.fresh {
		f.nextColumn()
	}

	if len(p.LineSegs) > 0 {
		f.paraSegs(p, ps, head)
	} else {
		f.paraComputed(p, ps, head)
	}
}

// paraSegs: 한글이 저장한 줄 배치 정보(lineseg)로 그린다.
func (f *flow) paraSegs(p *doc.Para, ps *doc.ParaShape, head []glyph) {
	e := f.e
	segs := p.LineSegs
	var paraTop int32 = -1
	startPage := e.cur
	var boxes []lineRect
	for i, seg := range segs {
		brk := false
		if i > 0 || true {
			if seg.Flags&1 != 0 && f.hasLine && !e.cur.fresh {
				brk = true
			} else if f.hasLine && seg.VertPos < f.lastVert-10 && !e.cur.fresh {
				brk = true
			}
		}
		if brk {
			if f.overflow {
				f.overflow = false
			} else if seg.Flags&2 != 0 && seg.Flags&1 == 0 && e.cur.col+1 < len(e.colX) {
				f.nextColumn()
			} else if seg.Flags&1 == 0 && e.cur.col+1 < len(e.colX) {
				f.nextColumn()
			} else {
				f.nextPage()
			}
		} else if f.overflow && seg.VertPos >= f.lastVert {
			// 같은 쪽 계속: 표 나눔 이후 정보와 맞지 않으면 커서 기준
			f.overflow = false
		}
		lb := lineBox{start: seg.TextPos, y: seg.VertPos, height: seg.LineHeight, textH: seg.TextHeight,
			baseline: seg.Baseline, spacing: seg.Spacing, x: seg.HorzPos, width: seg.HorzSize, first: i == 0, last: i == len(segs)-1}
		if i+1 < len(segs) {
			lb.end = segs[i+1].TextPos
		} else {
			lb.end = len(p.Text)
		}
		if lb.start > len(p.Text) {
			lb.start = len(p.Text)
		}
		if lb.end > len(p.Text) {
			lb.end = len(p.Text)
		}
		if lb.end < lb.start {
			lb.end = lb.start
		}
		if lb.width <= 0 {
			lb.x = ps.LeftMargin
			lb.width = f.colWidth() - ps.LeftMargin - ps.RightMargin
		}
		// 들여쓰기 보정 (HorzPos 가 문단 왼쪽 여백만 반영한 경우)
		if lb.x == ps.LeftMargin {
			if i == 0 && ps.Indent > 0 {
				lb.x += ps.Indent
				lb.width -= ps.Indent
			} else if i > 0 && ps.Indent < 0 {
				lb.x -= ps.Indent
				lb.width += ps.Indent
			}
		}
		if paraTop < 0 || e.cur != startPage {
			if e.cur != startPage {
				startPage = e.cur
				if len(boxes) > 0 {
					f.paraBorder(ps, boxes)
					boxes = boxes[:0]
				}
			}
			paraTop = seg.VertPos
		}
		ox, oy := f.colLeft(), e.bodyY
		var h []glyph
		if i == 0 {
			h = head
		}
		objs := e.drawLine(p, ps, lb, ox, oy, h, &e.cur.main)
		boxes = append(boxes, lineRect{y: oy + lb.y, h: lb.height + lb.spacing})
		f.lastVert = seg.VertPos
		f.y = seg.VertPos + seg.LineHeight + seg.Spacing
		f.hasLine = true
		e.cur.fresh = false
		f.placeObjects(p, objs, ox, oy+paraTop, oy+lb.y)
	}
	if len(boxes) > 0 {
		f.paraBorder(ps, boxes)
	}
	f.floating(p, paraTop)
}

type lineRect struct{ y, h int32 }

// paraComputed: 줄 배치 정보가 없을 때 직접 줄을 나눈다.
func (f *flow) paraComputed(p *doc.Para, ps *doc.ParaShape, head []glyph) {
	e := f.e
	lines := e.computeLines(p, ps, f.colWidth(), head)
	// 다음 문단이 새 쪽 위에 놓여 있고 그 위에 이 문단이 들어갈 자리가 있으면, 이 문단도 새 쪽으로
	if nx := f.next; nx != nil && len(nx.LineSegs) > 0 && !e.cur.fresh && len(lines) > 0 {
		var est int32 = ps.SpaceBefore + ps.SpaceAfter
		for _, l := range lines {
			est += l.height + l.spacing
		}
		nv := nx.LineSegs[0].VertPos
		if nv < f.y-10 && nv+200 >= est*7/10 {
			f.nextColumnOrPage()
		}
	}
	y := f.y + ps.SpaceBefore
	if e.cur.fresh {
		y = ps.SpaceBefore
		if y < 0 {
			y = 0
		}
	}
	var paraTop int32 = -1
	var boxes []lineRect
	for i, lb := range lines {
		if y+lb.height > e.bodyH && !e.cur.fresh {
			if len(boxes) > 0 {
				f.paraBorder(ps, boxes)
				boxes = boxes[:0]
			}
			f.nextColumnOrPage()
			y = 0
			paraTop = -1
		}
		lb.y = y
		if paraTop < 0 {
			paraTop = y
		}
		ox, oy := f.colLeft(), e.bodyY
		var h []glyph
		if i == 0 {
			h = head
		}
		objs := e.drawLine(p, ps, lb, ox, oy, h, &e.cur.main)
		boxes = append(boxes, lineRect{y: oy + y, h: lb.height + lb.spacing})
		e.cur.fresh = false
		f.hasLine = true
		f.lastVert = y
		y += lb.height + lb.spacing
		f.y = y
		f.placeObjects(p, objs, ox, oy+paraTop, oy+lb.y)
		y = f.y
	}
	if len(boxes) > 0 {
		f.paraBorder(ps, boxes)
	}
	f.y = y + ps.SpaceAfter
	f.lastVert = f.y
	if paraTop < 0 {
		paraTop = f.y
	}
	f.floating(p, paraTop)
}

func (f *flow) nextColumnOrPage() {
	if f.e.cur.col+1 < len(f.e.colX) {
		f.nextColumn()
	} else {
		f.nextPage()
	}
}

// paraBorder 는 문단 테두리/배경을 그린다.
func (f *flow) paraBorder(ps *doc.ParaShape, boxes []lineRect) {
	e := f.e
	bf := e.d.BorderFill(ps.BorderFillID)
	if bf == nil || (!hasBorder(bf) && bf.FillColor.IsNone()) {
		return
	}
	top := boxes[0].y
	bot := boxes[len(boxes)-1].y + boxes[len(boxes)-1].h
	x := f.colLeft() + ps.LeftMargin - ps.BorderOffset[0]
	w := f.colWidth() - ps.LeftMargin - ps.RightMargin + ps.BorderOffset[0] + ps.BorderOffset[1]
	top -= ps.BorderOffset[2]
	bot += ps.BorderOffset[3]
	drawBorderFill(&e.cur.bg, &e.cur.bg, x, top, w, bot-top, bf)
}

func hasBorder(bf *doc.BorderFill) bool {
	for _, b := range bf.Border {
		if b.Visible() {
			return true
		}
	}
	return false
}

// placed 는 줄 안에 놓인 글자처럼 취급 개체.
type placed struct {
	ctrl doc.Control
	x, y int32 // 개체 왼쪽 위 (외부 여백 제외)
}

// placeObjects 는 줄에 놓인 개체(표 등)를 그린다. 표는 쪽을 넘으면 나눈다.
func (f *flow) placeObjects(p *doc.Para, objs []placed, ox, paraTopAbs, lineTopAbs int32) {
	e := f.e
	for _, o := range objs {
		switch c := o.ctrl.(type) {
		case *doc.Table:
			f.bodyTable(c, o.x, o.y)
		default:
			e.drawObject(&e.cur.main, o.ctrl, o.x, o.y)
		}
	}
}

// bodyTable 은 본문에 표를 그리고, 아래쪽을 넘으면 다음 쪽으로 나눈다.
func (f *flow) bodyTable(t *doc.Table, x, y int32) {
	e := f.e
	g := e.tableGeom(t)
	if t.Caption != nil && t.Caption.Side == 2 {
		ch := e.boxHeight(t.Caption.Paras, t.Obj.Width)
		e.layoutBox(&e.cur.main, t.Caption.Paras, x, y, t.Obj.Width)
		y += ch + t.Caption.Gap
	}
	bottom := e.bodyY + e.bodyH
	r0 := 0
	headerRows := 0
	if t.RepeatHeader {
		headerRows = headerRowCount(t)
	}
	first := true
	for r0 < t.Rows {
		avail := bottom - y
		// 이 쪽에 들어가는 행
		r1 := r0
		base := g.rowY[r0]
		hdrH := int32(0)
		if !first && headerRows > 0 && r0 >= headerRows {
			hdrH = g.rowY[headerRows] - g.rowY[0]
		}
		for r1 < t.Rows && g.rowY[r1+1]-base+hdrH <= avail+50 {
			r1++
		}
		if r1 == r0 {
			// 한 행도 안 들어감
			if !e.cur.fresh && y > e.bodyY+100 {
				f.nextPage()
				y = e.bodyY
				first = false
				continue
			}
			r1 = r0 + 1 // 빈 쪽에도 안 들어가면 그냥 그림
		}
		yy := y
		if hdrH > 0 {
			e.drawTableRows(&e.cur.main, t, g, x, yy, 0, headerRows)
			yy += hdrH
		}
		e.drawTableRows(&e.cur.main, t, g, x, yy, r0, r1)
		yy += g.rowY[r1] - g.rowY[r0]
		e.cur.fresh = false
		r0 = r1
		if r0 < t.Rows {
			f.nextPage()
			f.overflow = true
			y = e.bodyY
			first = false
		} else {
			y = yy
		}
	}
	if t.Caption != nil && t.Caption.Side == 3 {
		e.layoutBox(&e.cur.main, t.Caption.Paras, x, y+t.Caption.Gap, t.Obj.Width)
	}
	if f.overflow {
		f.y = y - e.bodyY + t.Obj.OutMargin[3]
		f.lastVert = 0
	} else if !t.Obj.TreatAsChar && t.Obj.Wrap == doc.WrapTopBottom {
		if b := y - e.bodyY + t.Obj.OutMargin[3]; b > f.y {
			f.y = b
		}
	}
}

func headerRowCount(t *doc.Table) int {
	n := 0
	for _, c := range t.Cells {
		if c.Header && c.Row+c.RowSpan > n {
			n = c.Row + c.RowSpan
		}
	}
	if n == 0 {
		n = 1
	}
	if n >= t.Rows {
		return 0
	}
	return n
}

// floating 은 글자처럼 취급하지 않는 개체를 배치한다.
func (f *flow) floating(p *doc.Para, paraTop int32) {
	e := f.e
	for pos, c := range p.Controls {
		_ = pos
		var obj *doc.ObjPos
		switch o := c.(type) {
		case *doc.Table:
			obj = &o.Obj
		case *doc.Picture:
			obj = &o.Obj
		case *doc.Shape:
			obj = &o.Obj
		default:
			continue
		}
		if obj.TreatAsChar {
			continue
		}
		x, y := f.objPosition(obj, paraTop)
		if t, ok := c.(*doc.Table); ok && obj.VertRel == doc.RelPara {
			f.bodyTable(t, x, y)
			continue
		}
		target := &e.cur.main
		if obj.Wrap == doc.WrapBehind {
			target = &e.cur.bg
		} else if obj.Wrap == doc.WrapFront {
			target = &e.cur.fg
		}
		e.drawObject(target, c, x, y)
		// 자리 차지 개체가 커서보다 아래로 내려가면 (줄 정보 없는 문단) 커서 이동
		if obj.Wrap == doc.WrapTopBottom && obj.VertRel == doc.RelPara {
			bot := y - e.bodyY + obj.Height + obj.OutMargin[3]
			if bot > f.y {
				f.y = bot
			}
		}
	}
}

// objPosition 은 떠 있는 개체의 용지 기준 위치.
func (f *flow) objPosition(o *doc.ObjPos, paraTop int32) (int32, int32) {
	e := f.e
	var rx, rw int32
	switch o.HorzRel {
	case doc.RelPaper:
		rx, rw = 0, e.paperW
	case doc.RelPage:
		rx, rw = e.cur.bodyX, e.bodyW
	case doc.RelColumn:
		rx, rw = f.colLeft(), f.colWidth()
	default:
		rx, rw = f.colLeft(), f.colWidth()
	}
	var x int32
	switch o.HorzAlign {
	case 1:
		x = rx + (rw-o.Width)/2 + o.HorzOffset
	case 2:
		x = rx + rw - o.Width - o.HorzOffset
	case 3: // 안쪽
		if e.pageNum%2 == 0 {
			x = rx + rw - o.Width - o.HorzOffset
		} else {
			x = rx + o.HorzOffset
		}
	case 4: // 바깥쪽
		if e.pageNum%2 == 0 {
			x = rx + o.HorzOffset
		} else {
			x = rx + rw - o.Width - o.HorzOffset
		}
	default:
		x = rx + o.HorzOffset
	}
	var ry, rh int32
	switch o.VertRel {
	case doc.RelPaper:
		ry, rh = 0, e.paperH
	case doc.RelPage:
		ry, rh = e.bodyY, e.bodyH
	default:
		ry, rh = e.bodyY+paraTop, 0
	}
	var y int32
	switch o.VertAlign {
	case 1:
		y = ry + (rh-o.Height)/2 + o.VertOffset
	case 2:
		y = ry + rh - o.Height - o.VertOffset
	default:
		y = ry + o.VertOffset
	}
	return x, y
}

// ------------------------------------------------------------ 쪽 마무리

func (e *engine) endPage() {
	ps := e.cur
	p := ps.p
	sec := ps.sec
	odd := p.Number%2 == 1
	pick := func(arr [3]*doc.HeaderFooter) *doc.HeaderFooter {
		if odd && arr[2] != nil {
			return arr[2]
		}
		if !odd && arr[1] != nil {
			return arr[1]
		}
		return arr[0]
	}
	var top []Item
	pd := sec.Page
	if hf := pick(e.headers); hf != nil && !ps.hide.Header && !(ps.firstOfSec && sec.HideFirstHeader) {
		e.layoutBoxNum(&top, hf.Paras, ps.bodyX, pd.Top, e.bodyW, p.Number)
	}
	if hf := pick(e.footers); hf != nil && !ps.hide.Footer && !(ps.firstOfSec && sec.HideFirstFooter) {
		e.layoutBoxNum(&top, hf.Paras, ps.bodyX, e.paperH-pd.Bottom-pd.Footer, e.bodyW, p.Number)
	}
	if pn := e.pageNumPos; pn != nil && pn.Pos != 0 && !ps.hide.PageNum && !(ps.firstOfSec && sec.HideFirstPageNum) {
		e.drawPageNumber(&top, pn, ps, p.Number)
	}
	e.drawFootnotes(&top, ps)
	// 쪽 테두리
	if pb := sec.PageBorder; pb != nil && !ps.hide.Border {
		if bf := e.d.BorderFill(pb.BorderFillID); bf != nil && (hasBorder(bf) || !bf.FillColor.IsNone()) {
			var x, y, w, h int32
			if pb.FromPaper {
				x, y, w, h = pb.Offset[0], pb.Offset[2], e.paperW-pb.Offset[0]-pb.Offset[1], e.paperH-pb.Offset[2]-pb.Offset[3]
			} else {
				x, y = ps.bodyX-pb.Offset[0], e.bodyY-pb.Offset[2]
				w, h = e.bodyW+pb.Offset[0]+pb.Offset[1], e.bodyH+pb.Offset[2]+pb.Offset[3]
			}
			var bg []Item
			drawBorderFill(&bg, &top, x, y, w, h, bf)
			ps.bg = append(bg, ps.bg...)
		}
	}
	items := make([]Item, 0, len(ps.bg)+len(ps.main)+len(ps.fg)+len(top))
	items = append(items, ps.bg...)
	items = append(items, ps.main...)
	items = append(items, top...)
	items = append(items, ps.fg...)
	num := strconv.Itoa(p.Number)
	replaceMarker(items, pageNumMarker, num)
	p.Items = items
	e.pages = append(e.pages, p)
	e.cur = nil
}

func (e *engine) layoutBoxNum(items *[]Item, paras []*doc.Para, x, y, w int32, num int) {
	e.layoutBox(items, paras, x, y, w)
}

func (e *engine) drawPageNumber(items *[]Item, pn *doc.PageNumPos, ps *pageState, num int) {
	s := FormatNumber(num, pn.Format)
	if pn.Dash != "" {
		s = pn.Dash + " " + s + " " + pn.Dash
	} else {
		if pn.Prefix != "" {
			s = pn.Prefix + s
		}
		if pn.Suffix != "" {
			s = s + pn.Suffix
		}
	}
	u := utf16.Encode([]rune(s))
	f, _ := e.fontFor(0, doc.LangLatin)
	dx := make([]int32, len(u))
	e.m.Advances(f, u, dx)
	var w int32
	for i := range dx {
		dx[i] = dx[i] * int32(f.Ratio) / 100
		w += dx[i]
	}
	pd := ps.sec.Page
	pos := pn.Pos
	odd := num%2 == 1
	switch pos {
	case 7: // 바깥쪽 위
		pos = map[bool]int{true: 3, false: 1}[odd]
	case 8:
		pos = map[bool]int{true: 6, false: 4}[odd]
	case 9:
		pos = map[bool]int{true: 1, false: 3}[odd]
	case 10:
		pos = map[bool]int{true: 4, false: 6}[odd]
	}
	var x, y int32
	switch pos {
	case 1, 4:
		x = ps.bodyX
	case 2, 5:
		x = ps.bodyX + (e.bodyW-w)/2
	default:
		x = ps.bodyX + e.bodyW - w
	}
	if pos <= 3 {
		y = pd.Top + pd.Header/2 + f.Size/3
		if pd.Header < f.Size {
			y = pd.Top + f.Size
		}
	} else {
		y = e.paperH - pd.Bottom - pd.Footer/2 + f.Size/3
		if pd.Footer < f.Size {
			y = e.paperH - pd.Bottom
		}
	}
	*items = append(*items, &Text{X: x, Y: y, Font: f, Color: 0, Text: u, Dx: dx})
}

// replaceMarker 는 쪽 번호 자리 표시를 실제 문자열로 바꾼다.
func replaceMarker(items []Item, marker uint16, s string) {
	rep := utf16.Encode([]rune(s))
	for _, it := range items {
		t, ok := it.(*Text)
		if !ok {
			continue
		}
		idx := -1
		for i, c := range t.Text {
			if c == marker {
				idx = i
				break
			}
		}
		if idx < 0 {
			continue
		}
		w := t.Dx[idx]
		nt := make([]uint16, 0, len(t.Text)+len(rep))
		nd := make([]int32, 0, len(t.Text)+len(rep))
		nt = append(nt, t.Text[:idx]...)
		nd = append(nd, t.Dx[:idx]...)
		for range rep {
			nd = append(nd, w/int32(len(rep)))
		}
		nt = append(nt, rep...)
		nt = append(nt, t.Text[idx+1:]...)
		nd = append(nd, t.Dx[idx+1:]...)
		t.Text, t.Dx = nt, nd
	}
}

// paraHead 는 문단 번호/글머리표 글자를 만든다.
func (e *engine) paraHead(p *doc.Para, ps *doc.ParaShape) []glyph {
	if ps.HeadType == doc.HeadNone {
		return nil
	}
	var s string
	switch ps.HeadType {
	case doc.HeadBullet:
		if ps.HeadID >= 1 && ps.HeadID <= len(e.d.Bullets) {
			if c := e.d.Bullets[ps.HeadID-1].Char; c != 0 {
				s = string(c)
			}
		}
		if s == "" {
			s = "●"
		}
	case doc.HeadNumber, doc.HeadOutline:
		id := ps.HeadID
		if ps.HeadType == doc.HeadOutline {
			id = e.sec.OutlineNum
		}
		if id < 1 || id > len(e.d.Numberings) {
			return nil
		}
		nb := &e.d.Numberings[id-1]
		lv := ps.HeadLevel
		if lv < 0 || lv > 6 {
			return nil
		}
		cnt, ok := e.numCounters[id]
		if !ok {
			cnt = &[7]int{}
			for i := 0; i < 7; i++ {
				cnt[i] = nb.Starts[i] - 1
			}
			e.numCounters[id] = cnt
		}
		cnt[lv]++
		for i := lv + 1; i < 7; i++ {
			cnt[i] = nb.Starts[i] - 1
		}
		f := nb.Formats[lv]
		if f == "" {
			return nil
		}
		rs := []rune(f)
		var out []rune
		for i := 0; i < len(rs); i++ {
			if rs[i] == '^' && i+1 < len(rs) && rs[i+1] >= '1' && rs[i+1] <= '7' {
				l := int(rs[i+1] - '1')
				out = append(out, []rune(FormatNumber(cnt[l], nb.Types[l]))...)
				i++
				continue
			}
			out = append(out, rs[i])
		}
		s = string(out)
	}
	if s == "" {
		return nil
	}
	shape := p.ShapeAt(0)
	gs := e.appendString(nil, s, shape, -1)
	e.measure(gs)
	// 본문과의 간격 (글자 크기의 절반)
	f, _ := e.fontFor(shape, doc.LangHangul)
	gs = append(gs, glyph{pos: -1, kind: gZero, w: f.Size / 2, shape: shape})
	return gs
}
