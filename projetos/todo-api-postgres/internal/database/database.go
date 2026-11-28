// Package database cuida da conexão com o Postgres e da criação das tabelas.
package database

import (
	"context"
	_ "embed" // habilita a diretiva //go:embed (o "_" importa só pelos efeitos)
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// schema recebe o conteúdo de schema.sql em tempo de COMPILAÇÃO: o arquivo vai
// embutido no binário, então o executável não depende dele em produção
// (≈ um fs.readFileSync feito durante o build).
//
//go:embed schema.sql
var schema string

// Connect abre um pool de conexões com o Postgres e confirma que o banco responde.
//
// O pool (≈ new Pool() do node-postgres) mantém várias conexões abertas e
// empresta uma para cada query. É seguro usá-lo de várias goroutines ao mesmo tempo.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("configurar pool: %w", err)
	}

	// pgxpool.New não conecta de imediato; o Ping garante que o banco está acessível
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("conectar ao banco: %w", err)
	}
	return pool, nil
}

// Migrate cria as tabelas, se ainda não existirem.
//
// Projetos maiores usam ferramentas de migration (goose, golang-migrate), que
// versionam cada alteração do banco em arquivos numerados. Para uma tabela, isto basta.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, schema); err != nil {
		return fmt.Errorf("aplicar schema: %w", err)
	}
	return nil
}
