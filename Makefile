# Atalhos do projeto. Funciona como os "scripts" do package.json.
#
#   make run CAP=01   ->  roda capitulos/01-*/main.go no Docker
#   make ex  CAP=01   ->  roda os testes dos exercícios do capítulo 01

CAP ?= 00
DIR := $(firstword $(wildcard capitulos/$(CAP)-*))
GO  := docker compose run --rm go

.DEFAULT_GOAL := help
.PHONY: help list run ex test test-all fmt vet shell image check-cap todo todo-test todo-pg todo-pg-test todo-pg-psql todo-pg-down todo-ddd todo-ddd-test todo-ddd-psql todo-ddd-down

help: ## Mostra os comandos disponíveis
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

list: ## Lista os capítulos
	@ls -1 capitulos

run: check-cap ## Roda o main.go de um capítulo (ex: make run CAP=01)
	$(GO) go run ./$(DIR)

ex: check-cap ## Roda os testes dos exercícios de um capítulo (ex: make ex CAP=01)
	$(GO) go test -v ./$(DIR)/exercicios/...

test: check-cap ## Roda todos os testes de um capítulo
	$(GO) go test -v ./$(DIR)/...

test-all: ## Roda os testes do repositório inteiro (capítulos + projetos)
	$(GO) sh -c 'go test ./... && cd projetos/todo-api && go test ./... && cd ../todo-api-postgres && go test ./... && cd ../todo-api-ddd && go test ./...'

fmt: ## Formata todo o código com gofmt
	$(GO) gofmt -l -w .

vet: ## Análise estática com go vet (capítulos + projetos)
	$(GO) sh -c 'go vet ./... && cd projetos/todo-api && go vet ./... && cd ../todo-api-postgres && go vet ./... && cd ../todo-api-ddd && go vet ./...'

shell: ## Abre um terminal dentro do container Go
	$(GO) bash

image: ## (Re)constrói a imagem Docker
	docker compose build

todo: ## Sobe a API de tarefas em http://localhost:8080 (Ctrl+C para parar)
	docker compose up --build todo-api

todo-test: ## Roda os testes da API de tarefas
	docker compose run --rm -w /app/projetos/todo-api go go test -v ./...

check-cap:
	@if [ -z "$(DIR)" ]; then \
		echo "Capítulo '$(CAP)' não encontrado. Use 'make list' para ver os disponíveis."; \
		exit 1; \
	fi

# ─── API de tarefas com Postgres (projetos/todo-api-postgres) ───
TODO_PG := docker compose -f projetos/todo-api-postgres/compose.yml

todo-pg: ## Sobe a API com Postgres em http://localhost:8080 (Ctrl+C para parar)
	$(TODO_PG) up --build

todo-pg-test: ## Roda os testes da API com Postgres, inclusive os de integração
	$(TODO_PG) run --rm test

todo-pg-psql: ## Abre o psql no banco da API (com o Postgres rodando)
	$(TODO_PG) exec postgres psql -U todo -d todo

todo-pg-down: ## Para a API e o Postgres (os dados continuam salvos no volume)
	$(TODO_PG) down

# ─── API de tarefas com DDD + SOLID (projetos/todo-api-ddd) ───
TODO_DDD := docker compose -f projetos/todo-api-ddd/compose.yml

todo-ddd: ## Sobe a API DDD com Postgres em http://localhost:8080 (Ctrl+C para parar)
	$(TODO_DDD) up --build

todo-ddd-test: ## Roda todos os testes da API DDD (domínio, casos de uso, banco e HTTP)
	$(TODO_DDD) run --rm test

todo-ddd-psql: ## Abre o psql no banco da API DDD (com o Postgres rodando)
	$(TODO_DDD) exec postgres psql -U todo -d todo

todo-ddd-down: ## Para a API DDD e o Postgres (os dados continuam salvos no volume)
	$(TODO_DDD) down
