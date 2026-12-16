.PHONY: build package
build:
	VITE_ZUI_MOCK=0 npm --prefix web run build
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o build/linux-amd64/zerotier-zui ./cmd/zerotier-zui

package: build
	tar -czf build/zerotier-zui-linux-amd64.tar.gz -C build/linux-amd64 zerotier-zui
