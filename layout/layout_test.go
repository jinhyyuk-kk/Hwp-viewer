package layout

import (
	"os"
	"testing"

	"hwpviewer/doc"
	"hwpviewer/docload"
)

// 고정폭 측정기 (테스트용): 한글 1em, 그 외 0.5em
type fixedMeasurer struct{}

func (fixedMeasurer) Advances(f Font, s []uint16, out []int32) {
	for i, c := range s {
		if c >= 0x1100 {
			out[i] = f.Size
		} else {
			out[i] = f.Size / 2
		}
	}
}

func TestFormatNumber(t *testing.T) {
	cases := []struct {
		n, typ int
		want   string
	}{
		{3, 0, "3"}, {1, 1, "①"}, {4, 2, "IV"}, {9, 3, "ix"}, {2, 4, "B"}, {3, 5, "c"},
		{1, 8, "가"}, {14, 8, "하"}, {15, 8, "가"}, {2, 10, "ㄴ"}, {12, 12, "십이"}, {21, 13, "二十一"},
	}
	for _, c := range cases {
		if got := FormatNumber(c.n, c.typ); got != c.want {
			t.Errorf("FormatNumber(%d,%d)=%q want %q", c.n, c.typ, got, c.want)
		}
	}
}

func TestSolveSizes(t *testing.T) {
	// 3열 표: 첫 행은 1칸+2칸 병합, 둘째 행은 모두 1칸
	cells := []*doc.Cell{
		{Col: 0, ColSpan: 1, Width: 100}, {Col: 1, ColSpan: 2, Width: 500},
		{Col: 0, ColSpan: 1, Width: 100}, {Col: 1, ColSpan: 1, Width: 200}, {Col: 2, ColSpan: 1, Width: 300},
	}
	got := solveSizes(3, cells, func(c *doc.Cell) (int, int, int32) { return c.Col, c.ColSpan, c.Width })
	want := []int32{100, 200, 300}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("solveSizes=%v want %v", got, want)
		}
	}
}

// 줄 정보가 없는 긴 문단이 쪽을 넘으면 여러 쪽으로 나뉘어야 한다.
func TestComputedPagination(t *testing.T) {
	d := &doc.Document{CharShapes: []doc.CharShape{doc.DefaultCharShape()}, ParaShapes: []doc.ParaShape{{LineSpacingType: doc.LineSpacingPercent, LineSpacing: 160}}}
	s := &doc.Section{Page: doc.DefaultPageDef(), Columns: doc.ColumnDef{Count: 1}}
	text := []uint16{}
	for i := 0; i < 3000; i++ {
		text = append(text, '가')
	}
	text = append(text, doc.ChParaEnd)
	s.Paras = []*doc.Para{{Text: text, CharRuns: []doc.CharRun{{Pos: 0, Shape: 0}}}}
	d.Sections = []*doc.Section{s}
	pages := Layout(d, fixedMeasurer{})
	// 본문 폭 42520 / 1000 = 42자/줄, 3000자 = 72줄, 줄당 1600 → 본문 높이 72000 에 약 45줄 → 2쪽
	if len(pages) != 2 {
		t.Fatalf("pages=%d want 2", len(pages))
	}
	var chars int
	for _, p := range pages {
		for _, it := range p.Items {
			if tx, ok := it.(*Text); ok {
				chars += len(tx.Text)
				// 글자가 본문 영역 안에 있어야 한다
				if tx.Y > p.H-s.Page.Bottom-s.Page.Footer || tx.X < s.Page.Left-10 {
					t.Errorf("text out of body: x=%d y=%d", tx.X, tx.Y)
				}
			}
		}
	}
	if chars != 3000 {
		t.Fatalf("chars=%d want 3000", chars)
	}
}

// 실제 샘플이 있으면 쪽 수를 확인한다 (개발 환경 전용).
func TestSpecSample(t *testing.T) {
	path := os.Getenv("HWP_SPEC_SAMPLE")
	if path == "" {
		t.Skip("HWP_SPEC_SAMPLE 미지정")
	}
	d, err := docload.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	pages := Layout(d, fixedMeasurer{})
	if len(pages) != 70 {
		t.Fatalf("pages=%d want 70", len(pages))
	}
}
