# The only entry point. `make help` lists the targets.
.PHONY: help setup dev demo gen check e2e validate image
version := $(shell node -p 'require("./package.json").version' 2>/dev/null)
# The one of the Go in go.mod: another version on the path lines some things up differently.
gofmt = $(shell go env GOROOT)/bin/gofmt

help: ## This list
	@grep -hE '^[a-z0-9]+:.*##' $(MAKEFILE_LIST) | sed -E 's/:.*## /\t/' | expand -t 10

setup: ## Install what the page needs (Go fetches its own)
	npm ci --no-audit --no-fund

demo: dist/index.html ## The example company at http://localhost:8080, nothing leaves this machine
	go run . demo

dev: ## The same with the page rebuilt as you type, at http://localhost:5230
	@trap 'kill 0' EXIT; go run . demo & npm run -s dev

gen: ## The page's types from the operations
	npm run -s gen

check: gen ## Format, vet, tests, types, build
	@sh kit/unchanged.sh
	@test -z "$$($(gofmt) -l main.go internal)" || { $(gofmt) -l main.go internal; exit 1; }
	npm run -s build
	go vet ./...
	go test ./...
	npm run -s check
	@grep -q "version: '$(version)'" cell.yaml || { echo "cell.yaml names another version than package.json ($(version))"; exit 1; }

e2e: ## The pages in a browser (CHROMIUM=<path> uses one that is there)
	npm run -s build && npm run -s e2e

image: ## The container image
	docker build --build-arg VERSION=$(version) -t erp:$(version) .

validate: ## The official rules on every kind of invoice we write (needs Java; about a minute)
	scripts/validate.sh

dist/index.html:
	npm run -s build
