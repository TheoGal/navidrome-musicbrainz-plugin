VERSION ?= 0.0.0-dev

.PHONY: build test clean

build:
	mkdir -p dist
	tinygo build -target wasip1 -buildmode=c-shared -no-debug -ldflags "-X main.version=$(VERSION)" -o dist/plugin.wasm .
	sed 's/"version": "[^"]*"/"version": "$(VERSION)"/' manifest.json > dist/manifest.json
	rm -f dist/musicbrainz.ndp
	cd dist && zip -q musicbrainz.ndp manifest.json plugin.wasm

test:
	go vet ./internal/...
	go test ./internal/...

clean:
	rm -rf dist
