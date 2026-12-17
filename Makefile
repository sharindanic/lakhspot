.PHONY: setup build import run test stop

setup:            ## one-time: packages, plate model, certificate
	npm --prefix web install
	./scripts/fetch-models.sh
	./scripts/setup-certs.sh

build:
	npm --prefix web run build
	go build -o bin/lakhspot ./cmd/server
	go build -o bin/lakhspot-import ./cmd/import

EXTRA_CSV := $(wildcard data/raw/extra-ads.csv)

import: build     ## first time: make import ARGS=-fetch. Adds data/raw/extra-ads.csv when present.
	./bin/lakhspot-import $(if $(EXTRA_CSV),-csv $(EXTRA_CSV)) $(ARGS)

run: build
	./bin/lakhspot

test:
	go test ./...
	npm --prefix web test
