// Package svg 는 쪽 그리기 목록을 SVG 로 출력한다 (미리보기/검증용).
package svg

import (
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"

	"hwpviewer/doc"
	"hwpviewer/layout"
)

func color(c doc.Color) string {
	if c.IsNone() {
		return "none"
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R(), c.G(), c.B())
}

func esc(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;")
	return r.Replace(s)
}

func dash(style int, w int32) string {
	switch style {
	case 2, 6:
		return fmt.Sprintf(` stroke-dasharray="%d %d"`, w*6+60, w*3+40)
	case 3, 7:
		return fmt.Sprintf(` stroke-dasharray="%d %d"`, w+20, w*2+30)
	case 4, 5:
		return fmt.Sprintf(` stroke-dasharray="%d %d %d %d"`, w*6+60, w*2+30, w+20, w*2+30)
	}
	return ""
}

func family(face string) string {
	if layout.IsSerifFace(face) {
		return "NanumMyeongjo, serif"
	}
	return "NanumGothic, sans-serif"
}

// Write 는 한 쪽을 SVG 로 쓴다.
func Write(w io.Writer, p *layout.Page) {
	fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 %d %d" width="%.1fmm" height="%.1fmm">`+"\n",
		p.W, p.H, float64(p.W)*25.4/7200, float64(p.H)*25.4/7200)
	fmt.Fprintf(w, `<rect width="%d" height="%d" fill="#fff"/>`+"\n", p.W, p.H)
	for _, it := range p.Items {
		switch t := it.(type) {
		case *layout.Rect:
			fmt.Fprintf(w, `<rect x="%d" y="%d" width="%d" height="%d" fill="%s"/>`+"\n", t.X, t.Y, t.W, t.H, color(t.Fill))
		case *layout.Line:
			wd := t.Width
			if wd < 10 {
				wd = 10
			}
			fmt.Fprintf(w, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="%d"%s/>`+"\n", t.X1, t.Y1, t.X2, t.Y2, color(t.Color), wd, dash(t.Style, wd))
		case *layout.Text:
			writeText(w, t)
		case *layout.Image:
			mime := "image/" + t.Data.Ext
			if t.Data.Ext == "jpg" {
				mime = "image/jpeg"
			}
			fmt.Fprintf(w, `<image x="%d" y="%d" width="%d" height="%d" preserveAspectRatio="none" xlink:href="data:%s;base64,%s"/>`+"\n",
				t.X, t.Y, t.W, t.H, mime, base64.StdEncoding.EncodeToString(t.Data.Data))
		case *layout.Ellipse:
			fmt.Fprintf(w, `<ellipse cx="%d" cy="%d" rx="%d" ry="%d" fill="%s" stroke="%s" stroke-width="%d"/>`+"\n",
				t.X+t.W/2, t.Y+t.H/2, t.W/2, t.H/2, color(t.Fill), lineColor(t.Line), t.Line.Width)
		case *layout.Poly:
			var sb strings.Builder
			for _, pt := range t.Pts {
				fmt.Fprintf(&sb, "%d,%d ", pt[0], pt[1])
			}
			tag := "polyline"
			if t.Closed {
				tag = "polygon"
			}
			fmt.Fprintf(w, `<%s points="%s" fill="%s" stroke="%s" stroke-width="%d"%s/>`+"\n", tag, sb.String(), color(t.Fill), lineColor(t.Line), t.Line.Width, dash(t.Line.Type, t.Line.Width))
		}
	}
	fmt.Fprintln(w, "</svg>")
}

func lineColor(l doc.BorderLine) string {
	if !l.Visible() {
		return "none"
	}
	return color(l.Color)
}

func writeText(w io.Writer, t *layout.Text) {
	r := float64(t.Font.Ratio) / 100
	if r <= 0 {
		r = 1
	}
	var xs strings.Builder
	x := float64(t.X)
	var runes []rune
	i := 0
	for i < len(t.Text) {
		c := t.Text[i]
		var ru rune = rune(c)
		adv := t.Dx[i]
		n := 1
		if c >= 0xD800 && c < 0xDC00 && i+1 < len(t.Text) {
			ru = utf16.DecodeRune(rune(c), rune(t.Text[i+1]))
			adv += t.Dx[i+1]
			n = 2
		}
		px := float64(t.X) + (x-float64(t.X))/r
		fmt.Fprintf(&xs, "%.0f ", px)
		runes = append(runes, ru)
		x += float64(adv)
		i += n
	}
	style := ""
	if t.Font.Bold {
		style += ` font-weight="bold"`
	}
	if t.Font.Italic {
		style += ` font-style="italic"`
	}
	tr := ""
	if r != 1 {
		tr = fmt.Sprintf(` transform="matrix(%.3f 0 0 1 %.1f 0)"`, r, float64(t.X)*(1-r))
	}
	fmt.Fprintf(w, `<text x="%s" y="%d" font-family="%s" font-size="%d" fill="%s"%s%s xml:space="preserve">%s</text>`+"\n",
		strings.TrimSpace(xs.String()), t.Y, family(t.Font.Face), t.Font.Size, color(t.Color), style, tr, esc(string(runes)))
}
