BIN ?= $(HOME)/.local/bin/dgm
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build install desktop desktop-dev desktop-app desktop-install desktop-dev-install bundle-cli

build:
	go build -ldflags "$(LDFLAGS)" -o dgm .

# The docs folder and its welcome doc are created by Dogumentor itself on first run.
install:
	mkdir -p $(dir $(BIN))
	go build -ldflags "$(LDFLAGS)" -o $(BIN) .
	@echo "installed $(BIN) ($(VERSION))"

# The desktop app (Wails). Needs the wails3 CLI (go install
# github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0), Node 24 and pnpm.
desktop:
	cd desktop && PATH="$(HOME)/go/bin:$$PATH" wails3 build

desktop-dev:
	cd desktop && PATH="$(HOME)/go/bin:$$PATH" wails3 dev -config ./build/config.yml

# An .app bundle, so dgm review and the plan hook can start the app by its
# bundle id (or point DGM_DESKTOP_APP at it).
desktop-app:
	cd desktop && PATH="$(HOME)/go/bin:$$PATH" wails3 task darwin:package
	$(MAKE) bundle-cli APP=desktop/bin/Dogumentor.app

# The app carries dgm, so its first-run setup can install the command
# without a separate download. Universal (Apple silicon + Intel).
APP ?= desktop/bin/Dogumentor.app
bundle-cli:
	mkdir -p "$(APP)/Contents/Resources/bin"
	GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o /tmp/dgm-arm64 .
	GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o /tmp/dgm-amd64 .
	lipo -create -output "$(APP)/Contents/Resources/bin/dgm" /tmp/dgm-arm64 /tmp/dgm-amd64
	rm -f /tmp/dgm-arm64 /tmp/dgm-amd64
	codesign --force --sign - "$(APP)/Contents/Resources/bin/dgm"
	codesign --force --deep --sign - "$(APP)"

APP_DIR ?= $(HOME)/Applications

desktop-install: desktop-app
	mkdir -p "$(APP_DIR)"
	rm -rf "$(APP_DIR)/Dogumentor.app"
	cp -R desktop/bin/Dogumentor.app "$(APP_DIR)/Dogumentor.app"
	@echo "installed $(APP_DIR)/Dogumentor.app"

# A local build for development only: Safari's Web Inspector (right-click →
# Inspect) and the debug bridge (contrib/dev/debug.sh) are switched on.
# Releases never use these tags.
DEV_TAGS := devtools,dgmdebug

desktop-dev-install:
	cd desktop && PATH="$(HOME)/go/bin:$$PATH" wails3 task darwin:package EXTRA_TAGS=$(DEV_TAGS)
	$(MAKE) bundle-cli APP=desktop/bin/Dogumentor.app
	mkdir -p "$(APP_DIR)"
	rm -rf "$(APP_DIR)/Dogumentor.app"
	cp -R desktop/bin/Dogumentor.app "$(APP_DIR)/Dogumentor.app"
	@echo "installed $(APP_DIR)/Dogumentor.app (dev build: inspector and debug bridge on)"
