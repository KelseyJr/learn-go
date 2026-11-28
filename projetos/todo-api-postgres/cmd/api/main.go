// Ponto de entrada da API. Em projetos Go, cada executável fica em cmd/<nome>/main.go,
// e o main só monta as peças: configuração, banco de dados, dependências e servidor.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"todo/internal/database"
	"todo/internal/httpx"
	"todo/internal/task"
)

func main() {
	// Logger estruturado da biblioteca padrão (≈ pino/winston)
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error("servidor encerrado com erro", "err", err)
		os.Exit(1)
	}
}

// run concentra a inicialização e devolve error em vez de derrubar o processo
// em vários pontos. É um padrão comum no main de projetos Go.
func run() error {
	address := ":" + envOr("PORT", "8080") // ≈ process.env.PORT ?? "8080"
	databaseURL := envOr("DATABASE_URL", "postgres://todo:todo@localhost:5432/todo?sslmode=disable")
	logSQL := envOr("LOG_SQL", "false") == "true" // mostra no log os SQLs gerados pelo GORM

	// ─── Banco de dados ──────────────────────────────────────────────
	// Prazo de 10s para conectar: se o Postgres não responder, a API nem sobe
	connectCtx, cancelConnect := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelConnect()

	db, err := database.Connect(connectCtx, databaseURL, logSQL)
	if err != nil {
		return err
	}
	// Fecha as conexões quando run() terminar. Como os defers rodam em ordem inversa,
	// isso acontece DEPOIS do servidor HTTP parar (server.Shutdown, no fim da função).
	defer database.Close(db)

	// Cria a tabela "tasks" a partir da struct Task, se ela ainda não existir
	if err := database.Migrate(db, &task.Task{}); err != nil {
		return err
	}
	slog.Info("banco de dados pronto")

	// ─── Dependências ────────────────────────────────────────────────
	// Trocar o armazenamento é só esta linha. As versões anteriores usavam:
	//   store := task.NewMemoryStore()        (todo-api, em memória)
	//   store := task.NewPostgresStore(pool)  (esta API antes do GORM, com pgx)
	store := task.NewGormStore(db)
	handler := task.NewHandler(store)

	router := http.NewServeMux() // o roteador da biblioteca padrão (≈ express.Router())
	router.HandleFunc("GET /health", func(response http.ResponseWriter, request *http.Request) {
		// Closure: esta função anônima "enxerga" o db criado acima
		if err := database.Ping(request.Context(), db); err != nil {
			httpx.WriteError(response, http.StatusServiceUnavailable, "banco de dados indisponível")
			return
		}
		httpx.WriteJSON(response, http.StatusOK, map[string]string{"status": "ok"})
	})
	handler.RegisterRoutes(router)

	server := &http.Server{
		Addr:              address,
		Handler:           httpx.Logger(router), // todas as rotas passam pelo middleware
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// ─── Graceful shutdown ───────────────────────────────────────────
	// Este bloco é praticamente igual em todo projeto Go.

	// ctx é cancelado quando o processo recebe Ctrl+C (SIGINT) ou `docker stop` (SIGTERM)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ListenAndServe bloqueia, por isso roda numa goroutine (em "segundo plano")
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("servidor iniciado", "address", address)
		serverErr <- server.ListenAndServe()
	}()

	// Espera o que acontecer primeiro: o servidor falhar ou chegar um sinal de parada
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}

	// Para de aceitar conexões e espera as requisições em andamento terminarem (até 10s)
	slog.Info("encerrando servidor...")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return server.Shutdown(shutdownCtx)
}

// envOr lê uma variável de ambiente, ou devolve o fallback se ela estiver vazia.
func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
