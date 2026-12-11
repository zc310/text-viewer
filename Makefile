.DEFAULT_GOAL := help
# MyGo briefly writes architecture-specific Windows resources into the main
# package. Keep separate build invocations from racing, even with make -j.
.NOTPARALLEL:
.DELETE_ON_ERROR:

GO ?= go
MYGO = $(GO) tool mygo
VERSION ?= 0.0.1
OUT ?= dist
BUILD_FLAGS ?=
PLATFORMS ?= linux/amd64,linux/arm64,windows/amd64,windows/arm64,darwin/amd64,darwin/arm64

.PHONY: help dev build all release linux deb rpm windows macos macos-universal \
	linux-amd64 linux-arm64 windows-amd64 windows-arm64 macos-amd64 macos-arm64 \
	icons generate check doctor

help:
	@printf '%s\n' \
		'make build                 Build and package for the current host' \
		'make all VERSION=1.2.3     Build all six OS/architecture targets' \
		'make linux (or deb/rpm)    Build amd64 + arm64, producing both deb and rpm' \
		'make windows              Build amd64 + arm64 executables' \
		'make macos                Build amd64 + arm64 app bundles' \
		'make macos-universal      Build one app bundle for both Mac architectures' \
		'make linux-arm64          Build one target (also *-amd64, windows-*, macos-*)' \
		'make dev                  Run MyGo with live reload' \
		'make icons                Regenerate the 1024px PNG from resources/icon.svg' \
		'make generate             Regenerate MyGo localization accessors' \
		'make check                Run tests, gofmt, Go vet, and localization checks' \
		'Options: OUT=dist BUILD_FLAGS="-skip-installer -skip-dmg" MYGO="..."' \
		'Windows installers need NSIS; DMGs and Apple signing need macOS.'

dev:
	$(MYGO) dev

resources/icon.png: resources/icon.svg scripts/icon/main.go
	$(GO) run ./scripts/icon/main.go

icons:
	$(GO) run ./scripts/icon/main.go

generate: resources/icon.png
	$(MYGO) generate

build: generate
	$(MYGO) build -version "$(VERSION)" -o "$(OUT)" $(BUILD_FLAGS)

linux: PLATFORMS = linux/amd64,linux/arm64
windows: PLATFORMS = windows/amd64,windows/arm64
macos: PLATFORMS = darwin/amd64,darwin/arm64
macos-universal: PLATFORMS = darwin/universal
linux-amd64: PLATFORMS = linux/amd64
linux-arm64: PLATFORMS = linux/arm64
windows-amd64: PLATFORMS = windows/amd64
windows-arm64: PLATFORMS = windows/arm64
macos-amd64: PLATFORMS = darwin/amd64
macos-arm64: PLATFORMS = darwin/arm64

all linux windows macos macos-universal linux-amd64 linux-arm64 \
windows-amd64 windows-arm64 macos-amd64 macos-arm64: generate
	$(MYGO) build -platform "$(PLATFORMS)" -version "$(VERSION)" -o "$(OUT)" $(BUILD_FLAGS)

release: all
deb rpm: linux

check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo 'run gofmt -w . to format these files'; exit 1; }
	$(GO) test ./...
	$(GO) vet ./...
	$(MYGO) i18n check -generated

doctor:
	$(MYGO) doctor
