// Package api é um ADAPTADOR DE ENTRADA (infraestrutura): recebe requisições HTTP,
// chama os casos de uso e devolve JSON.
//
// Não há regra de negócio aqui. Se a mesma aplicação ganhasse uma CLI ou um
// consumidor de fila, eles seriam outros adaptadores chamando os mesmos casos de uso.
package api

import (
	"context"
	"net/http"
)

// NewRouter monta todas as rotas da API e aplica os middlewares.
//
// checkHealth é uma função entregue pelo main.go. A API não sabe que existe um
// Postgres: só sabe chamar "verifique se está tudo bem". Receber uma função é a
// forma mais simples de inverter uma dependência em Go (o "D" do SOLID).
func NewRouter(service TaskService, checkHealth func(ctx context.Context) error) http.Handler {
	router := http.NewServeMux()
	router.HandleFunc("GET /health", healthHandler(checkHealth))
	NewTaskHandler(service).RegisterRoutes(router)

	return logRequests(router) // todas as rotas passam pelo middleware de log
}

// healthHandler responde 200 se checkHealth não devolver erro, ou 503 se devolver.
func healthHandler(checkHealth func(ctx context.Context) error) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		if err := checkHealth(request.Context()); err != nil {
			writeError(response, http.StatusServiceUnavailable, "serviço indisponível")
			return
		}
		writeJSON(response, http.StatusOK, map[string]string{"status": "ok"})
	}
}
