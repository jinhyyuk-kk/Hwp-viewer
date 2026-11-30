// Package docload 는 파일 형식을 판별해 알맞은 파서로 읽는다.
package docload

import (
	"bytes"
	"errors"
	"os"

	"hwpviewer/doc"
	"hwpviewer/hwp5"
	"hwpviewer/hwpx"
)

func Load(path string) (*doc.Document, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadBytes(b)
}

func LoadBytes(b []byte) (d *doc.Document, err error) {
	defer func() {
		if r := recover(); r != nil {
			d = nil
			err = errors.New("문서를 해석하는 중 오류가 발생했습니다")
		}
	}()
	switch {
	case hwp5.IsCFB(b):
		return hwp5.Parse(b)
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		return hwpx.Parse(b)
	}
	return nil, errors.New("지원하지 않는 파일 형식입니다 (HWP/HWPX 만 지원)")
}
