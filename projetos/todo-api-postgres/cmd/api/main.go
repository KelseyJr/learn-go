// Ponto de entrada da API. Em projetos Go, cada executável fica em cmd/<nome>/main.go,
// e o main só monta as peças: configuração, banco de dados, rotas e servidor.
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

	"gorm.io/gorm"

	"todo/internal/database"
	"todo/internal/httpx"
	"todo/internal/task"
)

func main() {
	// Logger estruturado da biblioteca padrão (≈ pino/winston)
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error("servidor encerrado com erro", "err", err)
		os.Exit(1) // o único ponto do programa que encerra o processo
	}
}

// run liga as peças na ordem. Cada etapa é uma função própria, logo abaixo.
//
// As funções devolvem error em vez de chamar os.Exit ou log.Fatal: o os.Exit
// encerra o processo SEM executar os defers, e as conexões não seriam fechadas.
func run() error {
	config := loadConfig()

	db, err := setupDatabase(config.databaseURL, config.logSQL)
	if err != nil {
		return err
	}
	// Quem RECEBE a conexão é quem fecha. Este defer só roda quando run() terminar,
	// ou seja, depois que serve() parar o servidor HTTP: as requisições em andamento
	// terminam antes de o banco ser desconectado.
	defer func() {
		_ = database.Close(db)
		slog.Info("conexões com o banco fechadas")
	}()

	router := newRouter(db)
	return serve(config.address, router)
}

// config reúne as configurações lidas das variáveis de ambiente.
type config struct {
	address     string
	databaseURL string
	logSQL      bool
}

// loadConfig lê as variáveis de ambiente (≈ process.env), com valores padrão.
func loadConfig() config {
	return config{
		address:     ":" + envOr("PORT", "8080"),
		databaseURL: envOr("DATABASE_URL", "postgres://todo:todo@localhost:5432/todo?sslmode=disable"),
		logSQL:      envOr("LOG_SQL", "false") == "true", // mostra no log os SQLs gerados pelo GORM
	}
}

// setupDatabase conecta ao Postgres e cria as tabelas.
//
// Devolve a conexão ABERTA: quem chama é responsável por fechá-la. Por isso não há
// `defer database.Close(db)` aqui; ele fecharia a conexão assim que esta função retornasse.
func setupDatabase(databaseURL string, logSQL bool) (*gorm.DB, error) {
	// Prazo de 10s para conectar e migrar: se o Postgres não responder, a API nem sobe
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := database.Connect(ctx, databaseURL, logSQL)
	if err != nil {
		return nil, err
	}

	// Cria a tabela "tasks" a partir da struct Task, se ela ainda não existir
	if err := database.Migrate(db.WithContext(ctx), &task.Task{}); err != nil {
		_ = database.Close(db) // falhou no meio do caminho: fecha o que já foi aberto
		return nil, err
	}

	slog.Info("banco de dados pronto")
	return db, nil
}

// newRouter monta as dependências (store → handler) e registra as rotas.
// Devolve o roteador já embrulhado pelo middleware de log.
func newRouter(db *gorm.DB) http.Handler {
	// Trocar o armazenamento é só esta linha. As versões anteriores usavam:
	//   store := task.NewMemoryStore()        (todo-api, em memória)
	//   store := task.NewPostgresStore(pool)  (esta API antes do GORM, com pgx)
	store := task.NewGormStore(db)
	handler := task.NewHandler(store)

	router := http.NewServeMux() // o roteador da biblioteca padrão (≈ express.Router())
	router.HandleFunc("GET /health", healthCheck(db))
	handler.RegisterRoutes(router)

	return httpx.Logger(router) // todas as rotas passam pelo middleware
}

// healthCheck responde 200 se o banco estiver respondendo, ou 503 se não estiver.
//
// É uma função que DEVOLVE um handler: o handler devolvido "lembra" do db por
// closure (≈ uma factory de middleware no Express: const health = (db) => (req, res) => ...).
func healthCheck(db *gorm.DB) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		if err := database.Ping(request.Context(), db); err != nil {
			httpx.WriteError(response, http.StatusServiceUnavailable, "banco de dados indisponível")
			return
		}
		httpx.WriteJSON(response, http.StatusOK, map[string]string{"status": "ok"})
	}
}

// serve inicia o servidor HTTP e bloqueia até receber Ctrl+C ou `docker stop`.
// Então faz o graceful shutdown: para de aceitar conexões e espera as requisições
// em andamento terminarem (até 10s).
//
// Este bloco é praticamente igual em todo projeto Go.
func serve(address string, handler http.Handler) error {
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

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

	slog.Info("encerrando servidor...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

// envOr lê uma variável de ambiente, ou devolve o fallback se ela estiver vazia.
func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
