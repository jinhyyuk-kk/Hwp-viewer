package hwp5

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
)

// MS Compound File Binary (OLE2) 최소 구현 (읽기 전용).

const (
	cfbFreeSect   = 0xFFFFFFFF
	cfbEndOfChain = 0xFFFFFFFE
	cfbFATSect    = 0xFFFFFFFD
	cfbDIFATSect  = 0xFFFFFFFC
	cfbNoStream   = 0xFFFFFFFF
)

var cfbSignature = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

type cfbEntry struct {
	name  string
	typ   byte
	left  uint32
	right uint32
	child uint32
	start uint32
	size  uint64
}

type CFB struct {
	data       []byte
	sectorSize int
	miniSize   int
	miniCutoff uint64
	fat        []uint32
	miniFAT    []uint32
	entries    []cfbEntry
	ministream []byte
	paths      map[string]int // "BodyText/Section0" → entry index
}

func IsCFB(b []byte) bool {
	return len(b) >= 8 && string(b[:8]) == string(cfbSignature)
}

func OpenCFB(data []byte) (*CFB, error) {
	if len(data) < 512 || !IsCFB(data) {
		return nil, errors.New("OLE 복합 문서가 아닙니다")
	}
	le := binary.LittleEndian
	c := &CFB{data: data}
	shift := le.Uint16(data[30:])
	mshift := le.Uint16(data[32:])
	if shift < 7 || shift > 16 || mshift > shift {
		return nil, errors.New("잘못된 섹터 크기")
	}
	c.sectorSize = 1 << shift
	c.miniSize = 1 << mshift
	numFAT := le.Uint32(data[44:])
	firstDir := le.Uint32(data[48:])
	c.miniCutoff = uint64(le.Uint32(data[56:]))
	firstMiniFAT := le.Uint32(data[60:])
	numMiniFAT := le.Uint32(data[64:])
	firstDIFAT := le.Uint32(data[68:])
	numDIFAT := le.Uint32(data[72:])

	// DIFAT 수집
	var difat []uint32
	for i := 0; i < 109; i++ {
		v := le.Uint32(data[76+i*4:])
		if v != cfbFreeSect {
			difat = append(difat, v)
		}
	}
	sect := firstDIFAT
	perSect := c.sectorSize/4 - 1
	for i := uint32(0); i < numDIFAT && sect != cfbEndOfChain && sect != cfbFreeSect; i++ {
		b := c.sector(sect)
		if b == nil {
			return nil, errors.New("DIFAT 섹터 오류")
		}
		for j := 0; j < perSect; j++ {
			v := le.Uint32(b[j*4:])
			if v != cfbFreeSect {
				difat = append(difat, v)
			}
		}
		sect = le.Uint32(b[perSect*4:])
	}
	if uint32(len(difat)) > numFAT && numFAT > 0 {
		difat = difat[:numFAT]
	}
	// FAT
	for _, s := range difat {
		b := c.sector(s)
		if b == nil {
			return nil, fmt.Errorf("FAT 섹터 %d 오류", s)
		}
		for j := 0; j < c.sectorSize/4; j++ {
			c.fat = append(c.fat, le.Uint32(b[j*4:]))
		}
	}
	// 디렉터리
	dir, err := c.readChain(firstDir, -1)
	if err != nil {
		return nil, fmt.Errorf("디렉터리 읽기 실패: %v", err)
	}
	for off := 0; off+128 <= len(dir); off += 128 {
		e := dir[off : off+128]
		nl := int(le.Uint16(e[64:]))
		if nl > 64 {
			nl = 64
		}
		u := make([]uint16, 0, 32)
		for i := 0; i+1 < nl; i += 2 {
			v := le.Uint16(e[i:])
			if v == 0 {
				break
			}
			u = append(u, v)
		}
		ent := cfbEntry{
			name:  string(utf16.Decode(u)),
			typ:   e[66],
			left:  le.Uint32(e[68:]),
			right: le.Uint32(e[72:]),
			child: le.Uint32(e[76:]),
			start: le.Uint32(e[116:]),
			size:  le.Uint64(e[120:]),
		}
		if c.sectorSize == 512 {
			ent.size &= 0xFFFFFFFF
		}
		c.entries = append(c.entries, ent)
	}
	if len(c.entries) == 0 || c.entries[0].typ != 5 {
		return nil, errors.New("루트 디렉터리가 없습니다")
	}
	// 미니 FAT / 미니 스트림
	if numMiniFAT > 0 && firstMiniFAT != cfbEndOfChain {
		mf, err := c.readChain(firstMiniFAT, -1)
		if err == nil {
			for j := 0; j+4 <= len(mf); j += 4 {
				c.miniFAT = append(c.miniFAT, le.Uint32(mf[j:]))
			}
		}
	}
	root := c.entries[0]
	if root.start != cfbEndOfChain && root.size > 0 {
		ms, err := c.readChain(root.start, int64(root.size))
		if err == nil {
			c.ministream = ms
		}
	}
	c.paths = map[string]int{}
	visited := make([]bool, len(c.entries))
	c.walk(root.child, "", visited, 0)
	return c, nil
}

func (c *CFB) walk(idx uint32, prefix string, visited []bool, depth int) {
	if idx == cfbNoStream || int(idx) >= len(c.entries) || visited[idx] || depth > 64 {
		return
	}
	visited[idx] = true
	e := c.entries[idx]
	c.walk(e.left, prefix, visited, depth+1)
	c.walk(e.right, prefix, visited, depth+1)
	p := prefix + e.name
	c.paths[p] = int(idx)
	if e.typ == 1 { // storage
		c.walk(e.child, p+"/", visited, depth+1)
	}
}

func (c *CFB) sector(n uint32) []byte {
	off := (int64(n) + 1) * int64(c.sectorSize)
	if n >= cfbDIFATSect || off < 0 || off+int64(c.sectorSize) > int64(len(c.data)) {
		// 마지막 섹터가 잘린 파일 허용
		if n < cfbDIFATSect && off < int64(len(c.data)) && off >= 0 {
			b := make([]byte, c.sectorSize)
			copy(b, c.data[off:])
			return b
		}
		return nil
	}
	return c.data[off : off+int64(c.sectorSize)]
}

func (c *CFB) readChain(start uint32, size int64) ([]byte, error) {
	var out []byte
	if size > 0 {
		out = make([]byte, 0, size)
	}
	s := start
	limit := len(c.fat) + 1
	for n := 0; s != cfbEndOfChain; n++ {
		if n > limit {
			return nil, errors.New("FAT 순환")
		}
		b := c.sector(s)
		if b == nil {
			return nil, fmt.Errorf("섹터 %d 범위 오류", s)
		}
		out = append(out, b...)
		if size >= 0 && int64(len(out)) >= size {
			break
		}
		if int(s) >= len(c.fat) {
			return nil, errors.New("FAT 범위 오류")
		}
		s = c.fat[s]
	}
	if size >= 0 && int64(len(out)) > size {
		out = out[:size]
	}
	return out, nil
}

func (c *CFB) readMiniChain(start uint32, size int64) ([]byte, error) {
	out := make([]byte, 0, size)
	s := start
	for n := 0; s != cfbEndOfChain; n++ {
		if n > len(c.miniFAT)+1 {
			return nil, errors.New("미니 FAT 순환")
		}
		off := int64(s) * int64(c.miniSize)
		if off+int64(c.miniSize) > int64(len(c.ministream)) {
			if off < int64(len(c.ministream)) {
				out = append(out, c.ministream[off:]...)
				break
			}
			return nil, errors.New("미니 스트림 범위 오류")
		}
		out = append(out, c.ministream[off:off+int64(c.miniSize)]...)
		if int64(len(out)) >= size {
			break
		}
		if int(s) >= len(c.miniFAT) {
			return nil, errors.New("미니 FAT 범위 오류")
		}
		s = c.miniFAT[s]
	}
	if int64(len(out)) > size {
		out = out[:size]
	}
	return out, nil
}

// Stream 은 경로("BodyText/Section0")의 스트림 내용을 돌려준다.
func (c *CFB) Stream(path string) ([]byte, error) {
	idx, ok := c.paths[path]
	if !ok {
		// 대소문자 무시 검색
		for p, i := range c.paths {
			if strings.EqualFold(p, path) {
				idx, ok = i, true
				break
			}
		}
		if !ok {
			return nil, fmt.Errorf("스트림 없음: %s", path)
		}
	}
	e := c.entries[idx]
	if e.typ != 2 {
		return nil, fmt.Errorf("스트림이 아님: %s", path)
	}
	if e.size == 0 {
		return []byte{}, nil
	}
	if e.size > uint64(len(c.data))*2+1<<20 {
		return nil, fmt.Errorf("스트림 크기 이상: %s", path)
	}
	if e.size < c.miniCutoff {
		return c.readMiniChain(e.start, int64(e.size))
	}
	return c.readChain(e.start, int64(e.size))
}

func (c *CFB) Has(path string) bool {
	_, ok := c.paths[path]
	return ok
}

// List 는 prefix 로 시작하는 경로 목록.
func (c *CFB) List(prefix string) []string {
	var r []string
	for p := range c.paths {
		if strings.HasPrefix(p, prefix) {
			r = append(r, p)
		}
	}
	return r
}
