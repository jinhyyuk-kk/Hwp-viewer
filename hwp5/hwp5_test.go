package hwp5

import (
	"bytes"
	"compress/flate"
	"testing"
)

func TestParseRecordsExtendedSize(t *testing.T) {
	// tag=0x42, level=1, size=0xFFF → 다음 DWORD 가 실제 크기
	data := make([]byte, 5000)
	h := uint32(0x42) | 1<<10 | 0xFFF<<20
	b := []byte{byte(h), byte(h >> 8), byte(h >> 16), byte(h >> 24), 0x88, 0x13, 0, 0}
	b = append(b, data...)
	recs := parseRecords(b)
	if len(recs) != 1 || recs[0].tag != 0x42 || recs[0].level != 1 || len(recs[0].data) != 5000 {
		t.Fatalf("bad record %+v", recs)
	}
}

func TestInflateRaw(t *testing.T) {
	var buf bytes.Buffer
	w, _ := flate.NewWriter(&buf, flate.BestCompression)
	w.Write([]byte("한글 HWP 압축 테스트"))
	w.Close()
	out, err := inflate(buf.Bytes())
	if err != nil || string(out) != "한글 HWP 압축 테스트" {
		t.Fatalf("inflate: %q %v", out, err)
	}
}
