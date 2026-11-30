package layout

import (
	"hwpviewer/doc"
)

type tableGeom struct {
	colX []int32 // cols+1
	rowY []int32 // rows+1
}

// solveSizes 는 병합 셀을 포함한 셀 크기로 열(행) 크기를 구한다.
func solveSizes(n int, cells []*doc.Cell, idx func(*doc.Cell) (int, int, int32)) []int32 {
	size := make([]int32, n)
	known := make([]bool, n)
	for iter := 0; iter < n+2; iter++ {
		progress := false
		for _, c := range cells {
			s, span, w := idx(c)
			if s < 0 || s >= n {
				continue
			}
			if s+span > n {
				span = n - s
			}
			unknown := -1
			cnt := 0
			var sum int32
			for k := s; k < s+span; k++ {
				if known[k] {
					sum += size[k]
				} else {
					cnt++
					unknown = k
				}
			}
			if cnt == 1 {
				v := w - sum
				if v < 0 {
					v = 0
				}
				size[unknown] = v
				known[unknown] = true
				progress = true
			}
		}
		if !progress {
			// 남은 것: 병합 셀을 균등 분배
			done := true
			for _, c := range cells {
				s, span, w := idx(c)
				if s < 0 || s >= n {
					continue
				}
				if s+span > n {
					span = n - s
				}
				cnt := 0
				var sum int32
				for k := s; k < s+span; k++ {
					if known[k] {
						sum += size[k]
					} else {
						cnt++
					}
				}
				if cnt > 0 {
					per := (w - sum) / int32(cnt)
					if per < 0 {
						per = 0
					}
					for k := s; k < s+span; k++ {
						if !known[k] {
							size[k] = per
							known[k] = true
						}
					}
					done = false
					break
				}
			}
			if done {
				break
			}
		}
	}
	return size
}

func (e *engine) tableGeom(t *doc.Table) tableGeom {
	if g, ok := e.geomCache[t]; ok {
		return g
	}
	rows, cols := t.Rows, t.Cols
	for _, c := range t.Cells {
		if c.Row+c.RowSpan > rows {
			rows = c.Row + c.RowSpan
		}
		if c.Col+c.ColSpan > cols {
			cols = c.Col + c.ColSpan
		}
	}
	t.Rows, t.Cols = rows, cols
	colW := solveSizes(cols, t.Cells, func(c *doc.Cell) (int, int, int32) { return c.Col, c.ColSpan, c.Width })
	// 행 높이: 저장된 높이와 내용 높이 중 큰 값
	need := map[*doc.Cell]int32{}
	for _, c := range t.Cells {
		var w int32
		for k := c.Col; k < c.Col+c.ColSpan && k < cols; k++ {
			w += colW[k]
		}
		ch := e.boxHeight(c.Paras, w-c.Margin[0]-c.Margin[1]) + c.Margin[2] + c.Margin[3]
		h := c.Height
		if ch > h {
			h = ch
		}
		need[c] = h
	}
	rowH := solveSizes(rows, t.Cells, func(c *doc.Cell) (int, int, int32) { return c.Row, c.RowSpan, need[c] })
	// 병합 셀 내용이 더 크면 마지막 행 확장
	for _, c := range t.Cells {
		var sum int32
		for k := c.Row; k < c.Row+c.RowSpan && k < rows; k++ {
			sum += rowH[k]
		}
		if need[c] > sum && c.Row+c.RowSpan-1 < rows {
			rowH[c.Row+c.RowSpan-1] += need[c] - sum
		}
	}
	g := tableGeom{colX: make([]int32, cols+1), rowY: make([]int32, rows+1)}
	for i := 0; i < cols; i++ {
		g.colX[i+1] = g.colX[i] + colW[i] + t.CellSpacing
	}
	for i := 0; i < rows; i++ {
		g.rowY[i+1] = g.rowY[i] + rowH[i] + t.CellSpacing
	}
	e.geomCache[t] = g
	return g
}

func (e *engine) tableHeight(t *doc.Table) int32 {
	g := e.tableGeom(t)
	return g.rowY[len(g.rowY)-1]
}

// drawTableRows 는 [r0, r1) 행을 (x, y) 에 그린다. y 는 r0 행의 위.
func (e *engine) drawTableRows(items *[]Item, t *doc.Table, g tableGeom, x, y int32, r0, r1 int) {
	base := g.rowY[r0]
	tableBF := e.d.BorderFill(t.BorderFillID)
	var borders []Item
	for _, c := range t.Cells {
		if c.Row >= r1 || c.Row+c.RowSpan <= r0 {
			continue
		}
		cr0, cr1 := c.Row, c.Row+c.RowSpan
		if cr1 > len(g.rowY)-1 {
			cr1 = len(g.rowY) - 1
		}
		c0, c1 := c.Col, c.Col+c.ColSpan
		if c1 > len(g.colX)-1 {
			c1 = len(g.colX) - 1
		}
		if c0 >= c1 {
			continue
		}
		vis0, vis1 := cr0, cr1
		if vis0 < r0 {
			vis0 = r0
		}
		if vis1 > r1 {
			vis1 = r1
		}
		cx := x + g.colX[c0]
		cw := g.colX[c1] - g.colX[c0] - t.CellSpacing
		cy := y + g.rowY[vis0] - base
		ch := g.rowY[vis1] - g.rowY[vis0] - t.CellSpacing
		bf := e.d.BorderFill(c.BorderFillID)
		if bf == nil {
			bf = tableBF
		}
		if bf != nil {
			drawBorderFill(items, &borders, cx, cy, cw, ch, bf)
		}
		// 내용 (셀이 이 쪽에서 시작할 때만)
		if c.Row >= r0 && len(c.Paras) > 0 {
			fullH := g.rowY[cr1] - g.rowY[cr0] - t.CellSpacing
			inner := cw - c.Margin[0] - c.Margin[1]
			contentH := e.boxHeight(c.Paras, inner)
			ty := cy + c.Margin[2]
			free := fullH - c.Margin[2] - c.Margin[3] - contentH
			if free > 0 {
				if c.VAlign == 1 {
					ty += free / 2
				} else if c.VAlign == 2 {
					ty += free
				}
			}
			e.layoutBox(items, c.Paras, cx+c.Margin[0], ty, inner)
		}
	}
	*items = append(*items, borders...)
}

// drawTable 은 표 전체를 그린다 (쪽 나눔 없음).
func (e *engine) drawTable(items *[]Item, t *doc.Table, x, y int32) {
	g := e.tableGeom(t)
	if t.Caption != nil && t.Caption.Side == 2 {
		h := e.layoutBox(items, t.Caption.Paras, x, y, t.Obj.Width)
		y += h + t.Caption.Gap
	}
	e.drawTableRows(items, t, g, x, y, 0, t.Rows)
	if t.Caption != nil && t.Caption.Side == 3 {
		e.layoutBox(items, t.Caption.Paras, x, y+g.rowY[t.Rows]+t.Caption.Gap, t.Obj.Width)
	}
}

// drawBorderFill 은 배경을 fills 에, 테두리를 lines 에 넣는다.
func drawBorderFill(fills, lines *[]Item, x, y, w, h int32, bf *doc.BorderFill) {
	if bf == nil {
		return
	}
	if !bf.FillColor.IsNone() {
		*fills = append(*fills, &Rect{X: x, Y: y, W: w, H: h, Fill: bf.FillColor})
	} else if bf.Gradient != nil && len(bf.Gradient.Colors) > 0 {
		// 그러데이션은 첫/끝 색의 평균으로 단순화
		c1 := bf.Gradient.Colors[0]
		c2 := bf.Gradient.Colors[len(bf.Gradient.Colors)-1]
		avg := doc.Color(uint32((int(c1.R())+int(c2.R()))/2) | uint32((int(c1.G())+int(c2.G()))/2)<<8 | uint32((int(c1.B())+int(c2.B()))/2)<<16)
		*fills = append(*fills, &Rect{X: x, Y: y, W: w, H: h, Fill: avg})
	}
	b := bf.Border
	edge := func(bl doc.BorderLine, x1, y1, x2, y2 int32) {
		if !bl.Visible() {
			return
		}
		if bl.Type == 8 || bl.Type == 9 || bl.Type == 10 || bl.Type == 11 { // 이중선류
			wd := bl.Width
			if wd < 30 {
				wd = 30
			}
			dx, dy := int32(0), int32(0)
			if y1 == y2 {
				dy = wd
			} else {
				dx = wd
			}
			thin := wd / 3
			if thin < 10 {
				thin = 10
			}
			*lines = append(*lines, &Line{X1: x1 - dx/2, Y1: y1 - dy/2, X2: x2 - dx/2, Y2: y2 - dy/2, Width: thin, Color: bl.Color, Style: 1})
			*lines = append(*lines, &Line{X1: x1 + dx/2, Y1: y1 + dy/2, X2: x2 + dx/2, Y2: y2 + dy/2, Width: thin, Color: bl.Color, Style: 1})
			return
		}
		*lines = append(*lines, &Line{X1: x1, Y1: y1, X2: x2, Y2: y2, Width: bl.Width, Color: bl.Color, Style: bl.Type})
	}
	edge(b[0], x, y, x, y+h)
	edge(b[1], x+w, y, x+w, y+h)
	edge(b[2], x, y, x+w, y)
	edge(b[3], x, y+h, x+w, y+h)
	if bf.Diagonal.Visible() {
		if bf.DiagFlags&0x2 != 0 || bf.DiagFlags&0x1C != 0 { // 사선 \
			*lines = append(*lines, &Line{X1: x, Y1: y, X2: x + w, Y2: y + h, Width: bf.Diagonal.Width, Color: bf.Diagonal.Color, Style: bf.Diagonal.Type})
		}
		if bf.DiagFlags&0x1 != 0 || bf.DiagFlags&0xE0 != 0 { // 사선 /
			*lines = append(*lines, &Line{X1: x, Y1: y + h, X2: x + w, Y2: y, Width: bf.Diagonal.Width, Color: bf.Diagonal.Color, Style: bf.Diagonal.Type})
		}
	}
}

// drawObject 는 개체를 (x, y) 왼쪽 위에 그린다.
func (e *engine) drawObject(items *[]Item, c doc.Control, x, y int32) {
	switch o := c.(type) {
	case *doc.Table:
		e.drawTable(items, o, x, y)
	case *doc.Picture:
		e.drawPicture(items, o, x, y, o.Obj.Width, o.Obj.Height)
		if o.Caption != nil && o.Caption.Side == 3 {
			e.layoutBox(items, o.Caption.Paras, x, y+o.Obj.Height+o.Caption.Gap, o.Obj.Width)
		}
	case *doc.Shape:
		e.drawShape(items, o, x, y, o.Obj.Width, o.Obj.Height)
	case *doc.Equation:
		e.drawEquation(items, o, x, y)
	}
}

func (e *engine) drawPicture(items *[]Item, p *doc.Picture, x, y, w, h int32) {
	bin := e.d.Bin[p.BinRef]
	if bin != nil {
		im := &Image{X: x, Y: y, W: w, H: h, Data: bin, Crop: [4]float64{0, 0, 1, 1}}
		if p.ImgW > 0 && p.ImgH > 0 {
			l := float64(p.Crop[0]) / float64(p.ImgW)
			t := float64(p.Crop[1]) / float64(p.ImgH)
			r := float64(p.Crop[2]) / float64(p.ImgW)
			b := float64(p.Crop[3]) / float64(p.ImgH)
			if r > l && b > t && l >= 0 && t >= 0 && r <= 1.001 && b <= 1.001 {
				im.Crop = [4]float64{l, t, r, b}
			}
		}
		*items = append(*items, im)
	}
	if p.Border.Visible() && p.Border.Width > 0 {
		*items = append(*items, &Poly{Pts: [][2]int32{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, Closed: true, Fill: doc.NoColor, Line: p.Border})
	}
}

func (e *engine) drawShape(items *[]Item, s *doc.Shape, x, y, w, h int32) {
	sx := func(v int32) int32 {
		if s.OrigW > 0 {
			return x + int32(int64(v)*int64(w)/int64(s.OrigW))
		}
		return x + v
	}
	sy := func(v int32) int32 {
		if s.OrigH > 0 {
			return y + int32(int64(v)*int64(h)/int64(s.OrigH))
		}
		return y + v
	}
	switch s.Kind {
	case doc.ShapeRect:
		*items = append(*items, &Poly{Pts: [][2]int32{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, Closed: true, Fill: s.Fill, Line: s.Line})
	case doc.ShapeEllipse, doc.ShapeArc:
		*items = append(*items, &Ellipse{X: x, Y: y, W: w, H: h, Fill: s.Fill, Line: s.Line})
	case doc.ShapeLine:
		if len(s.Points) >= 2 {
			*items = append(*items, &Line{X1: sx(s.Points[0][0]), Y1: sy(s.Points[0][1]), X2: sx(s.Points[1][0]), Y2: sy(s.Points[1][1]), Width: s.Line.Width, Color: s.Line.Color, Style: s.Line.Type})
		} else {
			*items = append(*items, &Line{X1: x, Y1: y, X2: x + w, Y2: y + h, Width: s.Line.Width, Color: s.Line.Color, Style: s.Line.Type})
		}
	case doc.ShapePolygon, doc.ShapeCurve:
		if len(s.Points) >= 2 {
			pts := make([][2]int32, len(s.Points))
			for i, p := range s.Points {
				pts[i] = [2]int32{sx(p[0]), sy(p[1])}
			}
			*items = append(*items, &Poly{Pts: pts, Closed: s.Kind == doc.ShapePolygon, Fill: s.Fill, Line: s.Line})
		}
	case doc.ShapeContainer:
		var ew, eh int32
		for _, ch := range s.Children {
			if ch.X+ch.W > ew {
				ew = ch.X + ch.W
			}
			if ch.Y+ch.H > eh {
				eh = ch.Y + ch.H
			}
		}
		if s.OrigW > 0 && s.OrigH > 0 {
			ew, eh = s.OrigW, s.OrigH
		}
		if ew <= 0 {
			ew = 1
		}
		if eh <= 0 {
			eh = 1
		}
		for _, ch := range s.Children {
			cx := x + int32(int64(ch.X)*int64(w)/int64(ew))
			cy := y + int32(int64(ch.Y)*int64(h)/int64(eh))
			cw := int32(int64(ch.W) * int64(w) / int64(ew))
			chh := int32(int64(ch.H) * int64(h) / int64(eh))
			if ch.Picture != nil {
				e.drawPicture(items, ch.Picture, cx, cy, cw, chh)
			} else if ch.Shape != nil {
				e.drawShape(items, ch.Shape, cx, cy, cw, chh)
			}
		}
	}
	if len(s.Paras) > 0 {
		m := s.TextMargin
		inner := w - m[0] - m[1]
		ty := y + m[2]
		ch := e.boxHeight(s.Paras, inner)
		free := h - m[2] - m[3] - ch
		if free > 0 {
			if s.TextVAlign == 1 {
				ty += free / 2
			} else if s.TextVAlign == 2 {
				ty += free
			}
		}
		e.layoutBox(items, s.Paras, x+m[0], ty, inner)
	}
}

// drawEquation 은 수식 스크립트를 단순 글자로 표시한다 (수식 편집기 렌더링 미지원).
func (e *engine) drawEquation(items *[]Item, q *doc.Equation, x, y int32) {
	s := simplifyEquation(q.Script)
	if s == "" {
		return
	}
	size := q.Size
	if size <= 0 {
		size = 1000
	}
	f := Font{Face: "Times New Roman", Size: size, Ratio: 100, Italic: true}
	u := []uint16{}
	for _, r := range s {
		if r < 0x10000 {
			u = append(u, uint16(r))
		}
	}
	dx := make([]int32, len(u))
	e.m.Advances(f, u, dx)
	var tw int32
	for _, d := range dx {
		tw += d
	}
	if tw > q.Obj.Width && tw > 0 && q.Obj.Width > 0 {
		for i := range dx {
			dx[i] = dx[i] * q.Obj.Width / tw
		}
	}
	col := q.Color
	if col.IsNone() {
		col = 0
	}
	*items = append(*items, &Text{X: x, Y: y + q.Obj.Height*8/10, Font: f, Color: col, Text: u, Dx: dx})
}

func simplifyEquation(s string) string {
	repl := []struct{ a, b string }{
		{"times", "×"}, {"TIMES", "×"}, {"div", "÷"}, {"DIV", "÷"}, {"le", "≤"}, {"ge", "≥"}, {"LEQ", "≤"}, {"GEQ", "≥"},
		{"pi", "π"}, {"alpha", "α"}, {"beta", "β"}, {"theta", "θ"}, {"sqrt", "√"}, {"SQRT", "√"}, {"over", "/"}, {"OVER", "/"},
		{"cdot", "·"}, {"CDOT", "·"}, {"inf", "∞"}, {"INF", "∞"}, {"neq", "≠"}, {"NEQ", "≠"}, {"pm", "±"}, {"PM", "±"},
		{"rm", ""}, {"it", ""}, {"bold", ""}, {"left", ""}, {"right", ""}, {"LEFT", ""}, {"RIGHT", ""},
	}
	// 단어 단위 치환
	var out []rune
	rs := []rune(s)
	for i := 0; i < len(rs); {
		r := rs[i]
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			j := i
			for j < len(rs) && ((rs[j] >= 'a' && rs[j] <= 'z') || (rs[j] >= 'A' && rs[j] <= 'Z')) {
				j++
			}
			w := string(rs[i:j])
			done := false
			for _, p := range repl {
				if w == p.a {
					out = append(out, []rune(p.b)...)
					done = true
					break
				}
			}
			if !done {
				out = append(out, rs[i:j]...)
			}
			i = j
			continue
		}
		switch r {
		case '{', '}', '`', '~', '#':
			if r == '~' || r == '`' {
				out = append(out, ' ')
			}
		case '^':
			// 위첨자 표시는 생략
		case '_':
		default:
			out = append(out, r)
		}
		i++
	}
	return string(out)
}

// drawFootnotes 는 쪽 아래에 각주 내용을 그린다.
func (e *engine) drawFootnotes(items *[]Item, ps *pageState) {
	if len(ps.footnotes) == 0 {
		return
	}
	w := e.colW[0]
	x := ps.bodyX
	var total int32
	hs := make([]int32, len(ps.footnotes))
	for i, fn := range ps.footnotes {
		hs[i] = e.boxHeight(fn.Paras, w) + 200
		total += hs[i]
	}
	bottom := e.bodyY + e.bodyH
	y := bottom - total
	*items = append(*items, &Line{X1: x, Y1: y - 300, X2: x + w/3, Y2: y - 300, Width: 34, Color: 0, Style: 1})
	for i, fn := range ps.footnotes {
		num := e.fnNums[fn]
		f, _ := e.fontFor(0, doc.LangLatin)
		f.Size = f.Size * 9 / 10
		lbl := FormatNumber(num, 0) + ")"
		u := []uint16{}
		for _, r := range lbl {
			u = append(u, uint16(r))
		}
		dx := make([]int32, len(u))
		e.m.Advances(f, u, dx)
		var lw int32
		for _, d := range dx {
			lw += d
		}
		e.fnCurrent = num
		if hasAutoNum(fn.Paras) {
			e.layoutBox(items, fn.Paras, x, y, w)
		} else {
			*items = append(*items, &Text{X: x, Y: y + f.Size*85/100, Font: f, Text: u, Dx: dx})
			e.layoutBox(items, fn.Paras, x+lw+200, y, w-lw-200)
		}
		e.fnCurrent = 0
		y += hs[i]
	}
}

func hasAutoNum(ps []*doc.Para) bool {
	for _, p := range ps {
		for _, c := range p.Controls {
			if _, ok := c.(*doc.AutoNum); ok {
				return true
			}
		}
	}
	return false
}
