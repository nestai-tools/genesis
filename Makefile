BINDIR ?= $(HOME)/.local/bin

.PHONY: build
build:
	GOBIN="$(BINDIR)" go install ./cmd/genesis
