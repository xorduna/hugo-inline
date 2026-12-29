.PHONY: build build-go gui run web web-watch test e2e lint

GOFLAGS_REL = -trimpath -ldflags="-s -w"

# Run on macOS 12 and later (oldest Go supports), not only on this Mac's release.
export CGO_CFLAGS = -O2 -mmacosx-version-min=12.0
export CGO_LDFLAGS = -mmacosx-version-min=12.0
AMD64 = GOARCH=amd64 CGO_ENABLED=1 CC="clang -arch x86_64"

# Everything: the editor bundle, then the terminal command (bin/hugo-inline)
# and the desktop app (bin/hugo-inline.app). Universal binaries: they run on
# Apple Silicon and Intel Macs. Needs Node, Go and Xcode command line tools.
build: web build-go

# Go binaries only, with the web/dist bundle already in the repo (no Node needed).
build-go:
	mkdir -p bin/tmp
	go build $(GOFLAGS_REL) -o bin/tmp/cli-arm64 ./cmd/hugo-inline
	$(AMD64) go build $(GOFLAGS_REL) -o bin/tmp/cli-amd64 ./cmd/hugo-inline
	go build $(GOFLAGS_REL) -o bin/tmp/gui-arm64 ./cmd/hugo-inline-gui
	$(AMD64) go build $(GOFLAGS_REL) -o bin/tmp/gui-amd64 ./cmd/hugo-inline-gui
	lipo -create bin/tmp/cli-arm64 bin/tmp/cli-amd64 -output bin/hugo-inline
	rm -rf bin/hugo-inline.app
	mkdir -p bin/hugo-inline.app/Contents/MacOS bin/hugo-inline.app/Contents/Resources
	lipo -create bin/tmp/gui-arm64 bin/tmp/gui-amd64 -output bin/hugo-inline.app/Contents/MacOS/hugo-inline
	cp cmd/hugo-inline-gui/icon.icns bin/hugo-inline.app/Contents/Resources/icon.icns
	printf '%s\n' '<?xml version="1.0" encoding="UTF-8"?>' \
	  '<plist version="1.0"><dict>' \
	  '<key>CFBundleName</key><string>hugo-inline</string>' \
	  '<key>CFBundleIdentifier</key><string>dev.hugo-inline</string>' \
	  '<key>CFBundleExecutable</key><string>hugo-inline</string>' \
	  '<key>CFBundlePackageType</key><string>APPL</string>' \
	  '<key>CFBundleIconFile</key><string>icon</string>' \
	  '<key>NSHighResolutionCapable</key><true/>' \
	  '</dict></plist>' > bin/hugo-inline.app/Contents/Info.plist
	rm -rf bin/tmp

# Open the desktop app without building the bundle.
gui:
	go run ./cmd/hugo-inline-gui

# Run against the example site.
run:
	go run ./cmd/hugo-inline serve --site ./example

# Rebuild the editor bundle (needs Node).
web:
	cd web && npm ci && npm run typecheck && npm run build

web-watch:
	cd web && npm run watch

test:
	go test ./...

# End-to-end smoke test with the real hugo binary.
e2e:
	go test -tags e2e ./cmd/hugo-inline/

lint:
	gofmt -l . | (! grep .)
	go vet ./... && go vet -tags e2e ./...
	staticcheck ./...
	cd web && npm run typecheck
