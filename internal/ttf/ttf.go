// Package ttf 는 TrueType 글꼴의 글자 폭만 읽는 최소 파서다 (리눅스 개발용 측정기).
package ttf

import (
	"encoding/binary"
	"errors"
	"os"
)

type Font struct {
	unitsPerEm int
	advance    []uint16
	cmap       map[rune]uint16
}

func Load(path string) (*Font, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	be := binary.BigEndian
	if len(b) < 12 {
		return nil, errors.New("short")
	}
	n := int(be.Uint16(b[4:]))
	tables := map[string][]byte{}
	for i := 0; i < n; i++ {
		r := b[12+16*i:]
		tag := string(r[:4])
		off := be.Uint32(r[8:])
		ln := be.Uint32(r[12:])
		if int(off+ln) <= len(b) {
			tables[tag] = b[off : off+ln]
		}
	}
	f := &Font{cmap: map[rune]uint16{}}
	head, hhea, hmtx, cmap := tables["head"], tables["hhea"], tables["hmtx"], tables["cmap"]
	if head == nil || hhea == nil || hmtx == nil || cmap == nil {
		return nil, errors.New("missing tables")
	}
	f.unitsPerEm = int(be.Uint16(head[18:]))
	nh := int(be.Uint16(hhea[34:]))
	for i := 0; i < nh; i++ {
		f.advance = append(f.advance, be.Uint16(hmtx[4*i:]))
	}
	nt := int(be.Uint16(cmap[2:]))
	for i := 0; i < nt; i++ {
		pid := be.Uint16(cmap[4+8*i:])
		eid := be.Uint16(cmap[6+8*i:])
		off := be.Uint32(cmap[8+8*i:])
		if !(pid == 3 && (eid == 1 || eid == 10)) && pid != 0 {
			continue
		}
		st := cmap[off:]
		switch be.Uint16(st) {
		case 4:
			segX2 := int(be.Uint16(st[6:]))
			ends := st[14:]
			starts := st[16+segX2:]
			deltas := st[16+2*segX2:]
			ranges := st[16+3*segX2:]
			for s := 0; s < segX2/2; s++ {
				e := int(be.Uint16(ends[2*s:]))
				a := int(be.Uint16(starts[2*s:]))
				d := int(be.Uint16(deltas[2*s:]))
				ro := int(be.Uint16(ranges[2*s:]))
				for c := a; c <= e && c != 0xFFFF; c++ {
					var g int
					if ro == 0 {
						g = (c + d) & 0xFFFF
					} else {
						idx := 16 + 3*segX2 + 2*s + ro + 2*(c-a)
						if idx+2 > len(st) {
							continue
						}
						g = int(be.Uint16(st[idx:]))
						if g != 0 {
							g = (g + d) & 0xFFFF
						}
					}
					if g != 0 {
						f.cmap[rune(c)] = uint16(g)
					}
				}
			}
		case 12:
			ng := int(be.Uint32(st[12:]))
			for k := 0; k < ng; k++ {
				r := st[16+12*k:]
				a, e, g := be.Uint32(r), be.Uint32(r[4:]), be.Uint32(r[8:])
				for c := a; c <= e; c++ {
					f.cmap[rune(c)] = uint16(g + c - a)
				}
			}
		}
	}
	return f, nil
}

// Advance 는 size 크기에서 글자 r 의 진행폭.
func (f *Font) Advance(r rune, size int32) (int32, bool) {
	g, ok := f.cmap[r]
	if !ok {
		return size / 2, false
	}
	a := f.advance[len(f.advance)-1]
	if int(g) < len(f.advance) {
		a = f.advance[g]
	}
	return int32(int64(a) * int64(size) / int64(f.unitsPerEm)), true
}
