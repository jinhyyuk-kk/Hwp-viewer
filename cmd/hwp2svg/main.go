// hwp2svg: 문서를 쪽별 SVG 로 출력하는 개발/검증 도구 (리눅스용)
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"hwpviewer/docload"
	"hwpviewer/internal/ttf"
	"hwpviewer/layout"
	"hwpviewer/render/svg"
)

type measurer struct {
	sans, serif, sansB, serifB *ttf.Font
}

func (m *measurer) Advances(f layout.Font, s []uint16, out []int32) {
	ft := m.sans
	if layout.IsSerifFace(f.Face) {
		ft = m.serif
		if f.Bold && m.serifB != nil {
			ft = m.serifB
		}
	} else if f.Bold && m.sansB != nil {
		ft = m.sansB
	}
	for i, c := range s {
		if c >= 0xDC00 && c < 0xE000 {
			out[i] = 0
			continue
		}
		a, ok := ft.Advance(rune(c), f.Size)
		if !ok {
			if c < 0x80 {
				a = f.Size / 2
			} else {
				a = f.Size
			}
		}
		out[i] = a
	}
}

func main() {
	if len(os.Args) < 3 {
		fmt.Println("usage: hwp2svg file outdir [maxpages]")
		return
	}
	dir := "/usr/share/fonts/truetype/nanum/"
	m := &measurer{}
	var err error
	if m.sans, err = ttf.Load(dir + "NanumGothic.ttf"); err != nil {
		panic(err)
	}
	m.serif, _ = ttf.Load(dir + "NanumMyeongjo.ttf")
	m.sansB, _ = ttf.Load(dir + "NanumGothicBold.ttf")
	m.serifB, _ = ttf.Load(dir + "NanumMyeongjoBold.ttf")
	t0 := time.Now()
	d, err := docload.Load(os.Args[1])
	if err != nil {
		fmt.Println("error:", err)
		os.Exit(1)
	}
	t1 := time.Now()
	pages := layout.Layout(d, m)
	t2 := time.Now()
	fmt.Printf("pages=%d parse=%v layout=%v\n", len(pages), t1.Sub(t0), t2.Sub(t1))
	max := 1000
	if len(os.Args) > 3 {
		fmt.Sscan(os.Args[3], &max)
	}
	os.MkdirAll(os.Args[2], 0755)
	for i, p := range pages {
		if i >= max {
			break
		}
		f, _ := os.Create(filepath.Join(os.Args[2], fmt.Sprintf("p%03d.svg", i+1)))
		bw := bufio.NewWriter(f)
		svg.Write(bw, p)
		bw.Flush()
		f.Close()
	}
}
