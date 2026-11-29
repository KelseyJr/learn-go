// Ponto de entrada da API e COMPOSITION ROOT: o único lugar que conhece todas as
// camadas e as liga entre si. As camadas não se conhecem diretamente:
//
//	api (HTTP) ──▶ app (casos de uso) ──▶ domain/task (regras) ◀── postgres (banco)
//
// As setas apontam para quem é conhecido. O domínio não depende de ninguém, e
// o postgres depende do domínio para implementar a interface task.Repository.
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

	"todo/internal/api"
	"todo/internal/app"
	"todo/internal/postgres"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error("servidor encerrado com erro", "err", err)
		os.Exit(1) // o único ponto do programa que encerra o processo
	}
}

// run liga as peças na ordem. Cada etapa é uma função própria, logo abaixo.
func run() error {
	config := loadConfig()

	db, err := setupDatabase(config.databaseURL, config.logSQL)
	if err != nil {
		return err
	}
	// Quem recebe a conexão é quem fecha, depois que serve() parar o servidor
	defer func() {
		_ = postgres.Close(db)
		slog.Info("conexões com o banco fechadas")
	}()

	// ─── Ligação das camadas (injeção de dependência manual) ─────────
	repository := postgres.NewTaskRepository(db)     // adaptador de saída (banco)
	service := app.NewTaskService(repository, clock) // casos de uso

	// adaptador de entrada (HTTP); a função ensina o /health a verificar o banco
	router := api.NewRouter(service, func(ctx context.Context) error {
		return postgres.Ping(ctx, db)
	})

	return serve(config.address, router)
}

// clock informa "agora" para os casos de uso: em UTC e com precisão de
// microssegundos, que é a precisão com que o Postgres guarda datas.
func clock() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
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
		logSQL:      envOr("LOG_SQL", "false") == "true",
	}
}

// setupDatabase conecta ao Postgres e cria as tabelas. Devolve a conexão ABERTA:
// quem chama é responsável por fechá-la.
func setupDatabase(databaseURL string, logSQL bool) (*gorm.DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := postgres.Connect(ctx, databaseURL, logSQL)
	if err != nil {
		return nil, err
	}
	if err := postgres.Migrate(db.WithContext(ctx)); err != nil {
		_ = postgres.Close(db) // falhou no meio do caminho: fecha o que já foi aberto
		return nil, err
	}

	slog.Info("banco de dados pronto")
	return db, nil
}

// serve inicia o servidor HTTP e bloqueia até receber Ctrl+C ou `docker stop`.
// Então faz o graceful shutdown: para de aceitar conexões e espera as requisições
// em andamento terminarem (até 10s).
func serve(address string, handler http.Handler) error {
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("servidor iniciado", "address", address)
		serverErr <- server.ListenAndServe()
	}()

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
