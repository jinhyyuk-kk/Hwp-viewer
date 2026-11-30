// hwpdump: 문서 구조를 텍스트로 출력하는 개발용 도구
package main

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf16"

	"hwpviewer/doc"
	"hwpviewer/docload"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: hwpdump file [maxParas]")
		return
	}
	d, err := docload.Load(os.Args[1])
	if err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
	max := 40
	if len(os.Args) > 2 {
		fmt.Sscan(os.Args[2], &max)
	}
	fmt.Printf("faces: %v\n", d.FaceNames[0])
	fmt.Printf("charShapes=%d paraShapes=%d borderFills=%d bins=%d warnings=%v\n", len(d.CharShapes), len(d.ParaShapes), len(d.BorderFills), len(d.Bin), d.Warnings)
	for i, s := range d.Sections {
		fmt.Printf("== section %d page=%+v cols=%+v paras=%d\n", i, s.Page, s.Columns, len(s.Paras))
		for j, p := range s.Paras {
			if j >= max {
				break
			}
			dumpPara(d, p, "", j)
		}
	}
}

func text(p *doc.Para) string {
	var u []uint16
	for _, c := range p.Text {
		switch {
		case c == doc.ChFiller:
		case c == 9:
			u = append(u, '→')
		case c == 10:
			u = append(u, '↵')
		case c == 13:
		case c < 32:
			u = append(u, '[', '0'+c/10, '0'+c%10, ']')
		default:
			u = append(u, c)
		}
	}
	return string(utf16.Decode(u))
}

func dumpPara(d *doc.Document, p *doc.Para, ind string, j int) {
	t := text(p)
	if len([]rune(t)) > 80 {
		t = string([]rune(t)[:80]) + "…"
	}
	ps := d.ParaShape(p.ParaShape)
	fmt.Printf("%sP%d ps=%d(al%d L%d I%d) n=%d runs=%v brk=%v %q\n", ind, j, p.ParaShape, ps.Align, ps.LeftMargin, ps.Indent, len(p.Text), p.CharRuns, p.PageBreak, t)
	for _, l := range p.LineSegs {
		fmt.Printf("%s   ls %+v\n", ind, l)
	}
	for pos, c := range p.Controls {
		switch c := c.(type) {
		case *doc.Table:
			fmt.Printf("%s   @%d TABLE %dx%d obj=%+v bf=%d cells=%d\n", ind, pos, c.Rows, c.Cols, c.Obj, c.BorderFillID, len(c.Cells))
			for k, cell := range c.Cells {
				if k > 12 {
					fmt.Printf("%s     ...\n", ind)
					break
				}
				fmt.Printf("%s     cell r%d c%d span%dx%d %dx%d m=%v bf=%d va=%d\n", ind, cell.Row, cell.Col, cell.RowSpan, cell.ColSpan, cell.Width, cell.Height, cell.Margin, cell.BorderFillID, cell.VAlign)
				for q, cp := range cell.Paras {
					dumpPara(d, cp, ind+"       ", q)
				}
			}
		case *doc.Picture:
			fmt.Printf("%s   @%d PIC obj=%+v bin=%s crop=%v\n", ind, pos, c.Obj, c.BinRef, c.Crop)
		case *doc.Shape:
			fmt.Printf("%s   @%d SHAPE kind=%d obj=%+v children=%d paras=%d\n", ind, pos, c.Kind, c.Obj, len(c.Children), len(c.Paras))
			for _, ch := range c.Children {
				fmt.Printf("%s     child %d,%d %dx%d pic=%v shape=%v\n", ind, ch.X, ch.Y, ch.W, ch.H, ch.Picture != nil, ch.Shape != nil)
			}
			for q, cp := range c.Paras {
				dumpPara(d, cp, ind+"       ", q)
			}
		case *doc.HeaderFooter:
			fmt.Printf("%s   @%d HF footer=%v apply=%d paras=%d\n", ind, pos, c.IsFooter, c.Apply, len(c.Paras))
			for q, cp := range c.Paras {
				dumpPara(d, cp, ind+"       ", q)
			}
		default:
			fmt.Printf("%s   @%d %T %+v\n", ind, pos, c, c)
		}
	}
	_ = strings.TrimSpace
}
