.PHONY: all test mac windows
all: test windows mac

inspector/reader.apk: inspector/Reader.java inspector/AndroidManifest.xml inspector/build.sh
	./inspector/build.sh

test:
	go vet ./...
	go test ./...

windows: inspector/reader.apk
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w" -o dist/Blueitz.exe .

mac: inspector/reader.apk
	mkdir -p dist
	go build -buildvcs=false -trimpath -ldflags="-s -w" -o dist/blueitz .
	./macos/build.sh
