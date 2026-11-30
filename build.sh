#!/bin/sh
# 윈도우용 exe 빌드 (리눅스/맥/윈도우 어디서나 Go 만 있으면 됨, C 컴파일러 불필요)
# Go 1.20.x 로 빌드해야 윈도우 7/8 에서도 실행된다 (Go 1.21 부터 윈도우 10 이상만 지원).
set -e
cd "$(dirname "$0")"
export GOTOOLCHAIN=go1.20.14
mkdir -p dist
# 32비트: 32/64비트 윈도우 모두에서 실행, 메모리 사용이 더 적음 (저사양 권장)
GOOS=windows GOARCH=386   go build -trimpath -ldflags="-s -w -H windowsgui" -o dist/HwpViewer.exe   ./cmd/hwpviewer
# 64비트
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o dist/HwpViewer64.exe ./cmd/hwpviewer
ls -l dist
