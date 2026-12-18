BINDIR ?= $(HOME)/.local/bin

.PHONY: build
build:
	GOBIN="$(BINDIR)" go install ./cmd/genesis

.PHONY: release
release:
	python3 deploy/package.py
