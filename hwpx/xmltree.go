package hwpx

import (
	"bytes"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
)

// 가벼운 XML 트리 (네임스페이스 접두어는 버리고 local name 만 사용)
type node struct {
	name     string
	attrs    []xml.Attr
	children []*node
	text     string // 직접 포함된 문자 데이터 (hp:t 처리용으로 순서를 보존하기 위해 textParts 사용)
	parts    []part // 문자열과 자식의 순서
}

type part struct {
	text  string
	child *node
}

func parseXML(b []byte) (*node, error) {
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = false
	root := &node{name: "#root"}
	stack := []*node{root}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(root.children) > 0 {
				break // 손상된 꼬리 무시
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{name: t.Name.Local}
			if len(t.Attr) > 0 {
				n.attrs = make([]xml.Attr, len(t.Attr))
				copy(n.attrs, t.Attr)
			}
			top := stack[len(stack)-1]
			top.children = append(top.children, n)
			if top.name == "t" {
				top.parts = append(top.parts, part{child: n})
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			top := stack[len(stack)-1]
			if top.name == "t" {
				top.parts = append(top.parts, part{text: string(t)})
			} else if top.name == "script" || top.name == "paraHead" || top.name == "stringParam" {
				top.text += string(t)
			}
		}
	}
	return root, nil
}

func (n *node) attr(name string) string {
	for _, a := range n.attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func (n *node) has(name string) bool {
	for _, a := range n.attrs {
		if a.Name.Local == name {
			return true
		}
	}
	return false
}

func (n *node) int(name string, def int) int {
	s := n.attr(name)
	if s == "" {
		return def
	}
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		f, err2 := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err2 != nil {
			return def
		}
		return int(f)
	}
	return int(v)
}

func (n *node) i32(name string) int32 { return int32(n.int(name, 0)) }

func (n *node) bool(name string) bool {
	s := n.attr(name)
	return s == "1" || strings.EqualFold(s, "true")
}

func (n *node) child(name string) *node {
	if n == nil {
		return nil
	}
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

// find 는 하위 트리에서 처음 나오는 name 노드.
func (n *node) find(name string) *node {
	if n == nil {
		return nil
	}
	for _, c := range n.children {
		if c.name == name {
			return c
		}
		if f := c.find(name); f != nil {
			return f
		}
	}
	return nil
}

func (n *node) all(name string, out []*node) []*node {
	for _, c := range n.children {
		if c.name == name {
			out = append(out, c)
		} else {
			out = c.all(name, out)
		}
	}
	return out
}
