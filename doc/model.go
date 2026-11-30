// Package doc 는 HWP(5.0 바이너리)와 HWPX(OWPML) 를 공통으로 표현하는 문서 모델이다.
// 모든 길이 단위는 HWPUNIT (1/7200 inch) 이다.
package doc

// Color 는 0x00BBGGRR 형태(COLORREF)이다. NoColor 는 "없음/투명".
type Color uint32

const NoColor Color = 0xFFFFFFFF

func (c Color) IsNone() bool { return c&0xFF000000 != 0 }
func (c Color) R() uint8     { return uint8(c) }
func (c Color) G() uint8     { return uint8(c >> 8) }
func (c Color) B() uint8     { return uint8(c >> 16) }

// 언어 구분 (글꼴 슬롯)
const (
	LangHangul = iota
	LangLatin
	LangHanja
	LangJapanese
	LangOther
	LangSymbol
	LangUser
	LangCount
)

type Document struct {
	FaceNames   [LangCount][]string
	CharShapes  []CharShape
	ParaShapes  []ParaShape
	BorderFills []*BorderFill // 1-based 아이디: BorderFills[id-1]
	TabDefs     []TabDef
	Numberings  []Numbering // 1-based 아이디
	Bullets     []Bullet    // 1-based 아이디
	Bin         map[string]*BinData
	Sections    []*Section
	Warnings    []string
}

type BinData struct {
	Ext  string // "jpg", "png", "bmp" ...
	Data []byte
}

func (d *Document) BorderFill(id int) *BorderFill {
	if id <= 0 || id > len(d.BorderFills) {
		return nil
	}
	return d.BorderFills[id-1]
}

func (d *Document) CharShape(id int) *CharShape {
	if id < 0 || id >= len(d.CharShapes) {
		if len(d.CharShapes) == 0 {
			return &defaultCharShape
		}
		return &d.CharShapes[0]
	}
	return &d.CharShapes[id]
}

func (d *Document) ParaShape(id int) *ParaShape {
	if id < 0 || id >= len(d.ParaShapes) {
		if len(d.ParaShapes) == 0 {
			return &defaultParaShape
		}
		return &d.ParaShapes[0]
	}
	return &d.ParaShapes[id]
}

// FaceName 는 언어별 글꼴 이름을 돌려준다.
func (d *Document) FaceName(lang int, id int) string {
	if lang < 0 || lang >= LangCount {
		lang = LangHangul
	}
	l := d.FaceNames[lang]
	if id >= 0 && id < len(l) {
		return l[id]
	}
	if len(d.FaceNames[LangHangul]) > 0 {
		return d.FaceNames[LangHangul][0]
	}
	return ""
}

var defaultCharShape = CharShape{BaseSize: 1000, Color: 0, ShadeColor: NoColor,
	Ratio: [7]uint8{100, 100, 100, 100, 100, 100, 100}, RelSize: [7]uint8{100, 100, 100, 100, 100, 100, 100}}
var defaultParaShape = ParaShape{LineSpacingType: LineSpacingPercent, LineSpacing: 160}

// DefaultCharShape 는 문서에 글자 모양이 하나도 없을 때 쓰는 기본값.
func DefaultCharShape() CharShape { return defaultCharShape }

type Underline uint8

const (
	UnderlineNone Underline = iota
	UnderlineBottom
	UnderlineCenter // HWP 에서는 취소선과 같이 다룸
	UnderlineTop
)

type CharShape struct {
	FaceID       [7]uint16
	Ratio        [7]uint8 // 장평 %
	Spacing      [7]int8  // 자간 %
	RelSize      [7]uint8 // 상대 크기 %
	Offset       [7]int8  // 글자 위치 %
	BaseSize     int32    // 기준 크기 (HWPUNIT, 1000 = 10pt)
	Italic       bool
	Bold         bool
	Underline    Underline
	UnderShape   uint8 // 선 모양 (0 실선)
	Strike       bool
	StrikeShape  uint8
	Outline      bool
	Shadow       bool
	Emboss       bool
	Engrave      bool
	Superscript  bool
	Subscript    bool
	Color        Color
	UnderColor   Color
	ShadeColor   Color
	StrikeColor  Color
	BorderFillID uint16
}

const (
	AlignJustify = iota
	AlignLeft
	AlignRight
	AlignCenter
	AlignDistribute
	AlignDivide
)

const (
	LineSpacingPercent = iota
	LineSpacingFixed
	LineSpacingBetween // 여백만 지정
	LineSpacingAtLeast
)

const (
	HeadNone = iota
	HeadOutline
	HeadNumber
	HeadBullet
)

type ParaShape struct {
	Align           int
	LeftMargin      int32
	RightMargin     int32
	Indent          int32 // + 들여쓰기 / - 내어쓰기
	SpaceBefore     int32
	SpaceAfter      int32
	LineSpacingType int
	LineSpacing     int32 // percent 또는 HWPUNIT
	TabDefID        int
	HeadType        int
	HeadID          int // numbering / bullet ID (1-based)
	HeadLevel       int
	BorderFillID    int
	BorderOffset    [4]int32 // left, right, top, bottom
	BorderConnect   bool
	KeepWithNext    bool
	KeepLines       bool
	PageBreakBefore bool
	WidowOrphan     bool
	BreakLatinWord  bool // 영어: 단어 단위 (true) / 글자 단위
	BreakHangulWord bool // 한글: 어절 단위 (true) / 글자 단위
}

type TabDef struct {
	AutoLeft  bool
	AutoRight bool
	Tabs      []TabStop
}

type TabStop struct {
	Pos    int32
	Kind   int // 0 left 1 right 2 center 3 decimal
	Leader int
}

type Numbering struct {
	Formats [7]string // 수준별 형식 문자열 (^1. 등)
	Types   [7]int    // 번호 모양
	Start   int
	Starts  [7]int
}

type Bullet struct {
	Char rune
}

// 테두리 선
type BorderLine struct {
	Type  int   // 0 없음, 1 실선, 2 긴점선, 3 점선, ... (hwplib BorderType 기준)
	Width int32 // HWPUNIT
	Color Color
}

func (b BorderLine) Visible() bool { return b.Type != 0 && b.Width >= 0 }

type BorderFill struct {
	Border    [4]BorderLine // left, right, top, bottom
	Diagonal  BorderLine
	DiagFlags uint16 // bit: 사선 종류
	FillColor Color  // NoColor 면 채우기 없음
	PatColor  Color
	PatType   int
	Gradient  *Gradient
	ImageRef  string
}

type Gradient struct {
	Type   int
	Angle  int
	Colors []Color
}

// BorderWidthTable: HWP 테두리 굵기 인덱스 → HWPUNIT (mm * 7200 / 25.4)
var BorderWidthMM = [16]float64{0.1, 0.12, 0.15, 0.2, 0.25, 0.3, 0.4, 0.5, 0.6, 0.7, 1.0, 1.5, 2.0, 3.0, 4.0, 5.0}

func MMToHU(mm float64) int32 { return int32(mm*7200/25.4 + 0.5) }

// ---------------------------------------------------------------- 구역/문단

type PageDef struct {
	Width, Height int32 // 세로 방향 기준 용지 크기
	Landscape     bool  // true 면 가로(Width/Height 교환)
	Left, Right   int32
	Top, Bottom   int32
	Header        int32
	Footer        int32
	Gutter        int32
	GutterType    int // 0 왼쪽, 1 맞쪽, 2 위쪽
}

// PaperSize 는 방향을 반영한 실제 용지 크기.
func (p PageDef) PaperSize() (w, h int32) {
	if p.Landscape {
		return p.Height, p.Width
	}
	return p.Width, p.Height
}

func DefaultPageDef() PageDef {
	return PageDef{Width: 59528, Height: 84188, Left: 8504, Right: 8504, Top: 5668, Bottom: 4252, Header: 4252, Footer: 4252}
}

type ColumnDef struct {
	Count  int
	Gap    int32
	Widths []int32 // sameSz 가 아니면 단별 폭
	Gaps   []int32
	Line   BorderLine
}

type Section struct {
	Page    PageDef
	Columns ColumnDef
	Paras   []*Para
	// 쪽 번호 시작 (0 이면 이어서)
	PageStartNum                                       int
	PageStartsOn                                       int // 0 이어서, 1 짝수, 2 홀수 (쪽 번호를 짝/홀로 맞춤)
	HideFirstHeader, HideFirstFooter, HideFirstPageNum bool
	PageBorder                                         *PageBorder
	OutlineNum                                         int   // 개요 번호 모양 ID (1-based)
	TabStop                                            int32 // 기본 탭 간격
}

type PageBorder struct {
	BorderFillID int
	Offset       [4]int32
	FromPaper    bool // true: 종이 기준, false: 본문 기준
}

// 문단 텍스트 스트림의 특수 코드 (HWP 제어 문자와 동일)
const (
	ChLineBreak = 10
	ChParaEnd   = 13
	ChTab       = 9
	ChHyphen    = 24
	ChNbSpace   = 30
	ChFwSpace   = 31
	ChFiller    = 0xFFFF // 8 칸짜리 제어문자의 나머지 7칸
)

type CharRun struct {
	Pos   int // 텍스트 위치 (WCHAR 단위)
	Shape int
}

type LineSeg struct {
	TextPos    int
	VertPos    int32
	LineHeight int32
	TextHeight int32
	Baseline   int32
	Spacing    int32
	HorzPos    int32
	HorzSize   int32
	Flags      uint32
}

type Para struct {
	Text      []uint16 // 제어문자 포함 (8칸 제어문자는 첫칸=코드, 나머지 ChFiller)
	CharRuns  []CharRun
	LineSegs  []LineSeg
	Controls  map[int]Control // 텍스트 위치 → 컨트롤
	ParaShape int
	Style     int
	PageBreak bool // 쪽 나눔
	ColBreak  bool // 단 나눔
}

// IsCtrl8 은 HWP 에서 8칸을 차지하는 제어 문자인지 확인한다.
func IsCtrl8(c uint16) bool {
	switch c {
	case 1, 2, 3, 11, 12, 14, 15, 16, 17, 18, 21, 22, 23, // extended
		4, 5, 6, 7, 8, 9, 19, 20: // inline
		return true
	}
	return false
}

// ShapeAt 은 위치 pos 의 글자 모양 ID.
func (p *Para) ShapeAt(pos int) int {
	id := 0
	for _, r := range p.CharRuns {
		if r.Pos > pos {
			break
		}
		id = r.Shape
	}
	return id
}

// ---------------------------------------------------------------- 컨트롤

type Control interface{ isControl() }

// 개체 배치 기준
const (
	RelPaper = iota
	RelPage
	RelPara   // 세로: 문단
	RelColumn // 가로: 단
)

const (
	WrapSquare    = iota // 어울림
	WrapTopBottom        // 자리 차지
	WrapBehind           // 글 뒤로
	WrapFront            // 글 앞으로
)

// ObjPos 는 표/그림 등의 공통 개체 속성.
type ObjPos struct {
	TreatAsChar  bool
	AffectLine   bool
	VertRel      int // RelPaper, RelPage, RelPara
	HorzRel      int // RelPaper, RelPage, RelColumn, RelPara
	VertAlign    int // 0 top 1 center 2 bottom 3 inside 4 outside
	HorzAlign    int // 0 left 1 center 2 right 3 inside 4 outside
	VertOffset   int32
	HorzOffset   int32
	Width        int32
	Height       int32
	ZOrder       int32
	Wrap         int
	OutMargin    [4]int32 // left right top bottom
	FlowWithText bool
	AllowOverlap bool
}

type Table struct {
	Obj          ObjPos
	Rows, Cols   int
	CellSpacing  int32
	Padding      [4]int32
	BorderFillID int
	RepeatHeader bool
	PageBreak    int // 0 나누지 않음, 1 셀 단위, 2 나눔
	RowCellCount []int
	Cells        []*Cell
	Caption      *Caption
}

type Caption struct {
	Paras []*Para
	Side  int // 0 left 1 right 2 top 3 bottom
	Width int32
	Gap   int32
}

type Cell struct {
	Col, Row         int
	ColSpan, RowSpan int
	Width, Height    int32
	Margin           [4]int32 // left right top bottom
	BorderFillID     int
	VAlign           int // 0 top 1 center 2 bottom
	Header           bool
	Paras            []*Para
}

type Picture struct {
	Obj        ObjPos
	BinRef     string
	Crop       [4]int32 // left top right bottom (원본 기준)
	ImgW, ImgH int32    // 원본 크기(HWPUNIT, 알면)
	Border     BorderLine
	Caption    *Caption
}

const (
	ShapeRect = iota
	ShapeEllipse
	ShapeLine
	ShapePolygon
	ShapeArc
	ShapeCurve
	ShapeContainer
	ShapeOther
)

// Shape 는 그리기 개체(사각형/글상자/선/타원/다각형/묶음).
type Shape struct {
	Obj        ObjPos
	Kind       int
	Line       BorderLine
	Fill       Color
	Radius     int   // 둥근 사각형 곡률 %
	OrigW      int32 // 점 좌표계 기준 경계 상자 크기 (점/자식 좌표를 실제 크기로 맞출 때 사용)
	OrigH      int32
	Points     [][2]int32 // 선/다각형 좌표 (개체 내부 좌표)
	Paras      []*Para    // 글상자 내용
	TextMargin [4]int32
	TextVAlign int
	// 묶음 개체 자식: 위치는 개체 내부 좌표
	Children []*ShapeChild
	Caption  *Caption
}

// ShapeChild 는 묶음 내부 개체(위치 X,Y 크기 W,H 는 묶음 내부 좌표).
type ShapeChild struct {
	X, Y, W, H int32
	Shape      *Shape
	Picture    *Picture
}

type HeaderFooter struct {
	IsFooter bool
	Apply    int // 0 양쪽, 1 짝수, 2 홀수
	Paras    []*Para
	Height   int32
}

type PageNumPos struct {
	Format int // 번호 모양
	Pos    int // 0 없음 1 왼위 2 가운데위 3 오른위 4 왼아래 5 가운데아래 6 오른아래 7 바깥위 8 바깥아래 9 안위 10 안아래
	Prefix string
	Suffix string
	Dash   string
}

const (
	AutoNumPage = iota
	AutoNumFootnote
	AutoNumEndnote
	AutoNumPicture
	AutoNumTable
	AutoNumEquation
	AutoNumTotalPage = 100 // 내부용: 전체 쪽수
)

type AutoNum struct {
	Kind   int
	Format int
	Prefix string
	Suffix string
}

type NewNum struct {
	Kind int
	Num  int
}

type PageHide struct {
	Header, Footer, PageNum, MasterPage, Border, Fill bool
}

type SectionDef struct{}

// OutlineNumbering 은 구역의 개요 번호 ID (1-based, 0 이면 없음)

type ColumnCtrl struct{ Def ColumnDef }

type Footnote struct {
	Endnote bool
	Number  int
	Paras   []*Para
}

type Equation struct {
	Obj    ObjPos
	Script string
	Size   int32
	Color  Color
}

// 알 수 없는/표시하지 않는 컨트롤
type Unknown struct{ ID string }

type FieldBegin struct{ Kind string }
type FieldEnd struct{}

func (*Table) isControl()        {}
func (*Picture) isControl()      {}
func (*Shape) isControl()        {}
func (*HeaderFooter) isControl() {}
func (*PageNumPos) isControl()   {}
func (*AutoNum) isControl()      {}
func (*NewNum) isControl()       {}
func (*PageHide) isControl()     {}
func (*SectionDef) isControl()   {}
func (*ColumnCtrl) isControl()   {}
func (*Footnote) isControl()     {}
func (*Equation) isControl()     {}
func (*Unknown) isControl()      {}
func (*FieldBegin) isControl()   {}
func (*FieldEnd) isControl()     {}

// LangOf 는 글자가 어느 언어 슬롯 글꼴을 쓰는지 결정한다.
func LangOf(r rune) int {
	switch {
	case r < 0x80:
		return LangLatin
	case r >= 0xAC00 && r <= 0xD7A3, r >= 0x1100 && r <= 0x11FF, r >= 0x3130 && r <= 0x318F,
		r >= 0xA960 && r <= 0xA97F, r >= 0xD7B0 && r <= 0xD7FF:
		return LangHangul
	case r >= 0x4E00 && r <= 0x9FFF, r >= 0x3400 && r <= 0x4DBF, r >= 0xF900 && r <= 0xFAFF, r >= 0x20000 && r <= 0x2FFFF:
		return LangHanja
	case r >= 0x3040 && r <= 0x30FF, r >= 0x31F0 && r <= 0x31FF:
		return LangJapanese
	case r >= 0x80 && r <= 0x24F: // 라틴 확장
		return LangLatin
	case r >= 0x2000 && r <= 0x2BFF, r >= 0x3000 && r <= 0x303F, r >= 0x3200 && r <= 0x33FF,
		r >= 0xFF00 && r <= 0xFFEF, r >= 0x25A0 && r <= 0x27BF, r >= 0xE000 && r <= 0xF8FF:
		return LangSymbol
	}
	return LangOther
}
