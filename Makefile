.DEFAULT_GOAL := help

.PHONY: help run build test fmt vet check db-create db-drop db-reset

help: ## Show the available commands
	@grep -hE '^[a-z-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-11s\033[0m %s\n", $$1, $$2}'

run: ## Start the API (migrations run automatically)
	go run ./cmd/api

build: ## Compile the binary into bin/api
	go build -o bin/api ./cmd/api

test: ## Run all the tests
	go test ./... -count=1

fmt: ## Format the code
	go fmt ./...

vet: ## Look for suspicious code
	go vet ./...

check: fmt vet test ## Format, vet and test

db-create: ## Create the local databases
	createdb omahti || true
	createdb omahti_test || true

db-drop: ## Delete the local databases
	dropdb --if-exists omahti
	dropdb --if-exists omahti_test

db-reset: db-drop db-create ## Recreate the local databases from scratch
