# Local runner. The default target serves the prototype over the synthetic
# fixture, so the dashboard can be opened on this machine without anything
# else running.

PORT ?= 8080
DUCKDB ?= $(HOME)/money.duckdb
MANIFEST_SHA ?=
GENERATION ?= 1
RECEIPT ?=
BANK ?=
APPLY ?=

.DEFAULT_GOAL := preview
.PHONY: preview help test check build read-model verify export chunks receipt bank receipts hooks clean

preview:
	@echo "prototype: http://127.0.0.1:$(PORT)/prototype/   (Ctrl-C to stop)"
	@python3 -m http.server $(PORT)

help:
	@printf '%s\n' \
	  'make                 serve the prototype over the synthetic fixture' \
	  'make check           privacy scan, vet, tests, JS syntax' \
	  'make test            go test ./...' \
	  'make build           build the CLI into dist/finance' \
	  'make read-model      build dist/read-model.json from DUCKDB' \
	  'make verify          verify dist/read-model.json' \
	  'make export          write dist/export/expenses.csv from DUCKDB' \
	  'make chunks          cut dist/read-model.json into Space payloads' \
	  'make receipt         merge RECEIPT=<file> into DUCKDB (APPLY=1 to write)' \
	  'make bank            import BANK=<statement.csv> (APPLY=1 to write)' \
	  'make receipts        download the PENNY and Kaufland receipts' \
	  'make hooks           install the privacy and identity git hooks' \
	  'make clean           remove dist/' \
	  '' \
	  'variables: PORT=8080 DUCKDB=~/money.duckdb MANIFEST_SHA= GENERATION=1'

test:
	go test ./...

check:
	./scripts/privacy-scan.sh --all
	go vet ./...
	go test ./...
	node --check prototype/app.js
	node prototype/bars-geometry.test.js
	node prototype/avg-spending.test.js

build:
	go build -o dist/finance ./cmd/finance

read-model:
	@test -n "$(MANIFEST_SHA)" || { echo "set MANIFEST_SHA=<64 hex from the generation manifest>"; exit 1; }
	go run ./cmd/finance build -db "$(DUCKDB)" -manifest-sha "$(MANIFEST_SHA)" -generation "$(GENERATION)" -out dist/read-model.json

verify:
	go run ./cmd/finance verify -file dist/read-model.json

export:
	go run ./cmd/finance export -db "$(DUCKDB)" -generation "$(GENERATION)" -out dist/export

chunks:
	go run ./cmd/finance chunks -file dist/read-model.json -out dist/push

receipt:
	@test -n "$(RECEIPT)" || { echo "set RECEIPT=receipt.json [APPLY=1]"; exit 1; }
	go run ./cmd/finance receipt -file "$(RECEIPT)" -db "$(DUCKDB)" $(if $(APPLY),-apply)

bank:
	@test -n "$(BANK)" || { echo "set BANK=statement.csv [APPLY=1]"; exit 1; }
	go run ./cmd/finance bank -file "$(BANK)" -db "$(DUCKDB)" $(if $(APPLY),-apply)

receipts:
	./receipts/receipts.sh sync

hooks:
	./scripts/install-hooks.sh

clean:
	rm -rf dist
