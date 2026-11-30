package layout

import "strings"

// IsSerifFace 는 한글 글꼴 이름이 명조(바탕) 계열인지 추정한다. 설치되지 않은 글꼴의 대체에 쓴다.
func IsSerifFace(name string) bool {
	n := strings.ToLower(name)
	for _, k := range []string{"바탕", "명조", "batang", "myeongjo", "궁서", "serif", "times", "신문", "한양신명", "hy신명", "견명", "가는안상수", "휴먼옛", "태명", "중명"} {
		if strings.Contains(n, k) {
			return true
		}
	}
	return false
}
