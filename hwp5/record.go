package hwp5

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"encoding/binary"
	"errors"
	"io"
	"unicode/utf16"
)

// HWP 태그 (HWPTAG_BEGIN = 0x10)
const (
	tagDocumentProperties = 0x10
	tagIDMappings         = 0x11
	tagBinData            = 0x12
	tagFaceName           = 0x13
	tagBorderFill         = 0x14
	tagCharShape          = 0x15
	tagTabDef             = 0x16
	tagNumbering          = 0x17
	tagBullet             = 0x18
	tagParaShape          = 0x19
	tagStyle              = 0x1A
	tagDistributeDocData  = 0x1C

	tagParaHeader     = 0x42
	tagParaText       = 0x43
	tagParaCharShape  = 0x44
	tagParaLineSeg    = 0x45
	tagParaRangeTag   = 0x46
	tagCtrlHeader     = 0x47
	tagListHeader     = 0x48
	tagPageDef        = 0x49
	tagFootnoteShape  = 0x4A
	tagPageBorderFill = 0x4B
	tagShapeComponent = 0x4C
	tagTable          = 0x4D
	tagShapeLine      = 0x4E
	tagShapeRectangle = 0x4F
	tagShapeEllipse   = 0x50
	tagShapeArc       = 0x51
	tagShapePolygon   = 0x52
	tagShapeCurve     = 0x53
	tagShapeOLE       = 0x54
	tagShapePicture   = 0x55
	tagShapeContainer = 0x56
	tagCtrlData       = 0x57
	tagEqEdit         = 0x58
	tagShapeTextArt   = 0x5A
	tagMemoList       = 0x5D
)

type record struct {
	tag   uint16
	level uint16
	data  []byte
}

func parseRecords(b []byte) []record {
	var recs []record
	le := binary.LittleEndian
	for off := 0; off+4 <= len(b); {
		h := le.Uint32(b[off:])
		off += 4
		tag := uint16(h & 0x3FF)
		level := uint16((h >> 10) & 0x3FF)
		size := int(h >> 20)
		if size == 0xFFF {
			if off+4 > len(b) {
				break
			}
			size = int(le.Uint32(b[off:]))
			off += 4
		}
		if size < 0 || off+size > len(b) {
			// 잘린 레코드: 남은 만큼만
			size = len(b) - off
			if size < 0 {
				break
			}
		}
		recs = append(recs, record{tag: tag, level: level, data: b[off : off+size]})
		off += size
	}
	return recs
}

// inflate 은 HWP 의 raw deflate 압축을 푼다.
func inflate(b []byte) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(b))
	defer r.Close()
	var out bytes.Buffer
	out.Grow(len(b) * 4)
	_, err := io.Copy(&out, r)
	if err != nil && err != io.ErrUnexpectedEOF {
		if out.Len() == 0 {
			return nil, err
		}
	}
	return out.Bytes(), nil
}

// decryptDistribution 은 배포용 문서 스트림(ViewText)을 복호화한다.
// 첫 레코드(HWPTAG_DISTRIBUTE_DOC_DATA, 256 바이트)에서 키를 얻고 나머지를 AES-128 ECB 로 푼다.
func decryptDistribution(b []byte) ([]byte, error) {
	if len(b) < 4+256 {
		return nil, errors.New("배포용 문서 데이터가 짧습니다")
	}
	data := make([]byte, 256)
	copy(data, b[4:260])
	seed := binary.LittleEndian.Uint32(data[0:4])
	// MS Visual C rand() 기반 난독화 해제
	rnd := seed
	rand := func() uint32 {
		rnd = rnd*214013 + 2531011
		return (rnd >> 16) & 0x7FFF
	}
	var val byte
	n := 0
	for i := 0; i < 256; i++ {
		if n == 0 {
			val = byte(rand() & 0xFF)
			n = int(rand()&0xF) + 1
		}
		if i >= 4 {
			data[i] ^= val
		}
		n--
	}
	off := 4 + int(data[0]&0xF)
	key := data[off : off+16]
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	enc := b[260:]
	n16 := len(enc) / 16 * 16
	out := make([]byte, n16)
	for i := 0; i < n16; i += 16 {
		blk.Decrypt(out[i:i+16], enc[i:i+16])
	}
	return out, nil
}

// ------------------------------------------------------------ 바이트 리더

type rd struct {
	b   []byte
	off int
	err bool
}

func newRd(b []byte) *rd { return &rd{b: b} }

func (r *rd) left() int { return len(r.b) - r.off }
func (r *rd) eof() bool { return r.off >= len(r.b) }

func (r *rd) need(n int) bool {
	if r.off+n > len(r.b) {
		r.err = true
		r.off = len(r.b)
		return false
	}
	return true
}

func (r *rd) u8() uint8 {
	if !r.need(1) {
		return 0
	}
	v := r.b[r.off]
	r.off++
	return v
}
func (r *rd) i8() int8 { return int8(r.u8()) }
func (r *rd) u16() uint16 {
	if !r.need(2) {
		return 0
	}
	v := binary.LittleEndian.Uint16(r.b[r.off:])
	r.off += 2
	return v
}
func (r *rd) i16() int16 { return int16(r.u16()) }
func (r *rd) u32() uint32 {
	if !r.need(4) {
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b[r.off:])
	r.off += 4
	return v
}
func (r *rd) i32() int32 { return int32(r.u32()) }
func (r *rd) skip(n int) {
	if r.need(n) {
		r.off += n
	}
}

// str 는 WORD 길이 + WCHAR 배열 문자열.
func (r *rd) str() string {
	n := int(r.u16())
	if n == 0 || !r.need(n*2) {
		return ""
	}
	u := make([]uint16, n)
	for i := range u {
		u[i] = r.u16()
	}
	return string(utf16.Decode(u))
}

func (r *rd) wchar() string {
	c := r.u16()
	if c == 0 {
		return ""
	}
	return string(utf16.Decode([]uint16{c}))
}
