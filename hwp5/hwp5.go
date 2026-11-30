// Package hwp5 는 한글 5.0 바이너리(.hwp) 문서를 읽는다.
package hwp5

import (
	"errors"
	"fmt"
	"strings"

	"hwpviewer/doc"
)

type binItem struct {
	index int // DocInfo 의 BIN_DATA 순번 (1부터) = 그림의 BinItem ID
	id    uint16
	ext   string
	comp  uint16
	typ   uint16
}

type parser struct {
	doc        *doc.Document
	version    uint32
	compressed bool
	binItems   []binItem
}

// Parse 는 .hwp 파일 내용을 문서 모델로 바꾼다.
func Parse(data []byte) (*doc.Document, error) {
	cf, err := OpenCFB(data)
	if err != nil {
		return nil, err
	}
	fh, err := cf.Stream("FileHeader")
	if err != nil || len(fh) < 40 {
		return nil, errors.New("한글 문서가 아닙니다 (FileHeader 없음)")
	}
	if !strings.HasPrefix(string(fh[:17]), "HWP Document File") {
		return nil, errors.New("한글 문서 서명이 올바르지 않습니다")
	}
	p := &parser{doc: &doc.Document{Bin: map[string]*doc.BinData{}}}
	p.version = uint32(fh[32]) | uint32(fh[33])<<8 | uint32(fh[34])<<16 | uint32(fh[35])<<24
	prop := uint32(fh[36]) | uint32(fh[37])<<8 | uint32(fh[38])<<16 | uint32(fh[39])<<24
	p.compressed = prop&1 != 0
	if prop&2 != 0 {
		return nil, errors.New("암호가 걸린 문서는 열 수 없습니다")
	}
	distribution := prop&4 != 0

	readStream := func(name string, dist bool) ([]byte, error) {
		b, err := cf.Stream(name)
		if err != nil {
			return nil, err
		}
		if dist {
			b, err = decryptDistribution(b)
			if err != nil {
				return nil, err
			}
		}
		if p.compressed {
			u, err := inflate(b)
			if err != nil {
				return nil, fmt.Errorf("%s 압축 해제 실패: %v", name, err)
			}
			b = u
		}
		return b, nil
	}

	di, err := readStream("DocInfo", false)
	if err != nil {
		return nil, err
	}
	p.parseDocInfo(parseRecords(di))

	prefix := "BodyText/Section"
	if distribution {
		prefix = "ViewText/Section"
	}
	for i := 0; ; i++ {
		name := fmt.Sprintf("%s%d", prefix, i)
		if !cf.Has(name) {
			break
		}
		b, err := readStream(name, distribution)
		if err != nil {
			p.doc.Warnings = append(p.doc.Warnings, err.Error())
			continue
		}
		p.doc.Sections = append(p.doc.Sections, p.parseSection(parseRecords(b)))
	}
	if len(p.doc.Sections) == 0 {
		return nil, errors.New("본문 구역을 찾을 수 없습니다")
	}
	// 그림 데이터
	for _, bi := range p.binItems {
		name := fmt.Sprintf("BinData/BIN%04X.%s", bi.id, bi.ext)
		b, err := cf.Stream(name)
		if err != nil {
			// 확장자 대소문자 차이
			found := false
			for _, pth := range cf.List("BinData/") {
				if strings.EqualFold(pth, name) {
					b, err = cf.Stream(pth)
					found = err == nil
					break
				}
			}
			if !found {
				continue
			}
		}
		if bi.comp == 1 || (bi.comp == 0 && p.compressed) {
			if u, err := inflate(b); err == nil {
				b = u
			}
		}
		p.doc.Bin[fmt.Sprint(bi.index)] = &doc.BinData{Ext: strings.ToLower(bi.ext), Data: b}
	}
	return p.doc, nil
}
