// Package layout 은 문서 모델을 쪽(Page) 단위 그리기 목록으로 바꾼다.
// 모든 좌표는 용지 왼쪽 위 기준 HWPUNIT(1/7200 inch).
package layout

import "hwpviewer/doc"

// Font 는 그리기용 글꼴 지정.
type Font struct {
	Face   string
	Size   int32 // em 크기 (HWPUNIT)
	Bold   bool
	Italic bool
	Ratio  int // 장평 % (100 = 기본)
}

// Measurer 는 글자 폭을 잰다. 결과는 장평/자간 적용 전, Size 기준 HWPUNIT.
type Measurer interface {
	Advances(f Font, s []uint16, out []int32)
}

type Item interface{ isItem() }

// Text: (X, Y) 는 첫 글자의 기준선 시작점. Dx[i] 는 i 번째 UTF-16 단위 다음까지의 진행폭.
type Text struct {
	X, Y  int32
	Font  Font
	Color doc.Color
	Text  []uint16
	Dx    []int32
}

type Line struct {
	X1, Y1, X2, Y2 int32
	Width          int32
	Color          doc.Color
	Style          int // BorderLine.Type
}

type Rect struct {
	X, Y, W, H int32
	Fill       doc.Color
}

// Image: Crop 은 원본 이미지에서 사용할 영역 비율(0..1) left, top, right, bottom.
type Image struct {
	X, Y, W, H int32
	Data       *doc.BinData
	Crop       [4]float64
}

type Ellipse struct {
	X, Y, W, H int32
	Fill       doc.Color
	Line       doc.BorderLine
}

type Poly struct {
	Pts    [][2]int32
	Closed bool
	Fill   doc.Color
	Line   doc.BorderLine
}

func (*Text) isItem()    {}
func (*Line) isItem()    {}
func (*Rect) isItem()    {}
func (*Image) isItem()   {}
func (*Ellipse) isItem() {}
func (*Poly) isItem()    {}

type Page struct {
	W, H      int32 // 용지 크기 (방향 반영)
	Landscape bool
	Number    int // 표시 쪽 번호
	Section   int
	Items     []Item
}
