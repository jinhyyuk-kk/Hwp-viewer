package layout

import (
	"strconv"
	"strings"
)

var hangulSyl = []rune("가나다라마바사아자차카타파하")
var hangulJamo = []rune("ㄱㄴㄷㄹㅁㅂㅅㅇㅈㅊㅋㅌㅍㅎ")
var hanjaNum = []string{"", "一", "二", "三", "四", "五", "六", "七", "八", "九", "十"}
var hangulNum = []string{"", "일", "이", "삼", "사", "오", "육", "칠", "팔", "구", "십"}

func roman(n int) string {
	if n <= 0 || n >= 4000 {
		return strconv.Itoa(n)
	}
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var b strings.Builder
	for i, v := range vals {
		for n >= v {
			b.WriteString(syms[i])
			n -= v
		}
	}
	return b.String()
}

func cyc(list []rune, n int) string {
	if n <= 0 {
		return strconv.Itoa(n)
	}
	return string(list[(n-1)%len(list)])
}

func smallNum(names []string, n int) string {
	if n <= 0 || n > 99 {
		return strconv.Itoa(n)
	}
	if n <= 10 {
		return names[n]
	}
	t, o := n/10, n%10
	s := ""
	if t > 1 {
		s = names[t]
	}
	s += names[10]
	if o > 0 {
		s += names[o]
	}
	return s
}

// FormatNumber 는 HWP 번호 모양에 따라 숫자를 문자열로 바꾼다.
func FormatNumber(n int, typ int) string {
	switch typ {
	case 1: // ①
		if n >= 1 && n <= 20 {
			return string(rune(0x2460 + n - 1))
		}
	case 2:
		return roman(n)
	case 3:
		return strings.ToLower(roman(n))
	case 4:
		if n >= 1 {
			return string(rune('A' + (n-1)%26))
		}
	case 5:
		if n >= 1 {
			return string(rune('a' + (n-1)%26))
		}
	case 6: // Ⓐ
		if n >= 1 {
			return string(rune(0x24B6 + (n-1)%26))
		}
	case 7: // ⓐ
		if n >= 1 {
			return string(rune(0x24D0 + (n-1)%26))
		}
	case 8:
		return cyc(hangulSyl, n)
	case 9: // ㉮
		if n >= 1 {
			return string(rune(0x326E + (n-1)%14))
		}
	case 10:
		return cyc(hangulJamo, n)
	case 11: // ㉠
		if n >= 1 {
			return string(rune(0x3260 + (n-1)%14))
		}
	case 12:
		return smallNum(hangulNum, n)
	case 13:
		return smallNum(hanjaNum, n)
	case 14: // ㊀
		if n >= 1 && n <= 10 {
			return string(rune(0x3280 + n - 1))
		}
	}
	return strconv.Itoa(n)
}
