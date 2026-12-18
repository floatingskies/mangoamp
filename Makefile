# Mangoamp build helpers.
#
# Requires Go 1.24+ on PATH.
BINARY  := mangoamp
GUI_BINARY := mangoamp-gui
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.5.3)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build run doctor test vet fmt tidy install clean release list gui build-gui test-gui install-gui

all: build

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) .

run: build
	./$(BINARY)

# Report the audio backend, config, and line-up for this machine.
doctor: build
	./$(BINARY) --doctor

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

tidy:
	go mod tidy

# Install into $GOBIN, or ~/.local/bin when GOBIN is unset.
install:
	@dir="$${GOBIN:-$$HOME/.local/bin}"; mkdir -p "$$dir"; \
	go build -trimpath -ldflags "$(LDFLAGS)" -o "$$dir/$(BINARY)" .; \
	echo "installed $$dir/$(BINARY)"

# GTK4 desktop edition (Rust). Needs GTK4 development files.
build-gui:
	MANGOAMP_VERSION="$(patsubst v%,%,$(VERSION))" cargo build --release --manifest-path gui/Cargo.toml

test-gui:
	cargo test --manifest-path gui/Cargo.toml

gui: build-gui
	./gui/target/release/$(GUI_BINARY)

# Install the GUI binary, desktop entry and freedesktop icon.
install-gui: build-gui
	@dir="$${GOBIN:-$$HOME/.local/bin}"; share="$${XDG_DATA_HOME:-$$HOME/.local/share}"; \
	apps="$$share/applications"; icons="$$share/icons"; \
	mkdir -p "$$dir" "$$apps" "$$icons"; \
	install -m 0755 gui/target/release/$(GUI_BINARY) "$$dir/$(GUI_BINARY)"; \
	rm -f "$$apps/mangoamp.desktop"; \
	cp -R gui/assets/hicolor "$$icons/"; \
	sed "s|^Exec=.*|Exec=\"$$dir/$(GUI_BINARY)\"|" gui/io.github.floatingskies.Mangoamp.desktop > "$$apps/io.github.floatingskies.Mangoamp.desktop"; \
	chmod 0644 "$$apps/io.github.floatingskies.Mangoamp.desktop"; \
	if command -v update-desktop-database >/dev/null 2>&1; then update-desktop-database "$$apps" >/dev/null 2>&1 || true; fi; \
	if command -v gtk-update-icon-cache >/dev/null 2>&1; then gtk-update-icon-cache -f -t "$$icons/hicolor" >/dev/null 2>&1 || true; fi; \
	echo "installed $$dir/$(GUI_BINARY), $$apps/io.github.floatingskies.Mangoamp.desktop and icons in $$icons/hicolor"
# Cross-compile the release archives locally (mirrors the GitHub workflow).
release:
	@version="$(VERSION)"; version="$${version#v}"; mkdir -p dist; \
	for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do \
		goos="$${target%/*}"; goarch="$${target#*/}"; \
		name="mangoamp_$${version}_$${goos}_$${goarch}"; bin="mangoamp"; \
		[ "$$goos" = windows ] && bin="mangoamp.exe"; \
		CGO_ENABLED=0 GOOS="$$goos" GOARCH="$$goarch" \
			go build -trimpath -ldflags "$(LDFLAGS)" -o "dist/$$bin" . || exit 1; \
		if [ "$$goos" = windows ]; then (cd dist && zip -q "$${name}.zip" "$$bin"); \
		else (cd dist && tar -czf "$${name}.tar.gz" "$$bin"); fi; \
		rm -f "dist/$$bin"; \
	done; \
	(cd dist && if command -v sha256sum >/dev/null 2>&1; then sha256sum mangoamp_* > checksums.txt; else shasum -a 256 mangoamp_* > checksums.txt; fi); \
	ls -l dist

clean:
	rm -rf dist $(BINARY)
