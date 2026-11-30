//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("hwpviewer 는 윈도우 전용 프로그램입니다. 리눅스에서는 cmd/hwp2svg 로 미리보기를 만들 수 있습니다.")
}
