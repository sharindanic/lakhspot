.PHONY: setup build import run test stop

setup:            ## one-time: packages, plate model, certificate
	npm --prefix web install
	./scripts/fetch-models.sh
	./scripts/setup-certs.sh

build:
	npm --prefix web run build
	go build -o bin/lakhspot ./cmd/server
	go build -o bin/lakhspot-import ./cmd/import

import: build     ## first time: make import ARGS=-fetch
	./bin/lakhspot-import $(ARGS)

run: build
	./bin/lakhspot

test:
	go test ./...
	npm --prefix web test
