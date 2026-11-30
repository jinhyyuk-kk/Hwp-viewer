//go:build windows

package main

import (
	"reflect"
	"testing"
)

func TestParseRange(t *testing.T) {
	got, err := parseRange("1-3, 5, 7-", 8)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{0, 1, 2, 4, 6, 7}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if _, err := parseRange("x", 3); err == nil {
		t.Fatal("expected error")
	}
}

func TestSequence(t *testing.T) {
	j := &printJob{s: printSettings{copies: 2, collate: true, duplex: duplexLong}}
	got := j.sequence([]int{0, 1, 2}, false)
	// 홀수 쪽 문서 양면 2부: 부 사이에 빈 쪽
	if want := []int{0, 1, 2, -1, 0, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestManualSplit(t *testing.T) {
	// 2~6쪽(인덱스 1..5) 5쪽: 장 = (2,3) (4,5) (6,빈)
	f, b := manualSplit([]int{1, 2, 3, 4, 5}, 1, false)
	if !reflect.DeepEqual(f, []int{1, 3, 5}) || !reflect.DeepEqual(b, []int{2, 4, -1}) {
		t.Fatalf("got %v %v", f, b)
	}
	f, b = manualSplit([]int{0, 1, 2}, 2, true)
	if !reflect.DeepEqual(f, []int{0, 2, 0, 2}) || !reflect.DeepEqual(b, []int{-1, 1, -1, 1}) {
		t.Fatalf("copies/reverse got %v %v", f, b)
	}
}

func TestPaperCode(t *testing.T) {
	if paperCode(210, 297) != 9 || paperCode(297, 210) != 9 || paperCode(257, 364) != 12 || paperCode(100, 100) != 0 {
		t.Fatal("paperCode")
	}
}
