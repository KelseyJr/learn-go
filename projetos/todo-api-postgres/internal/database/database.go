// Package database cuida da conexão com o Postgres via GORM e da criação das tabelas.
package database

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Connect abre a conexão com o Postgres pelo GORM e confirma que o banco responde.
//
// O *gorm.DB devolvido (≈ o `db` do Drizzle/Prisma) já mantém um pool de conexões
// por baixo e é seguro para usar de várias goroutines ao mesmo tempo.
//
// Com logSQL = true, todo SQL que o GORM gerar aparece no log: ótimo para aprender
// o que cada método do GORM vira no banco.
func Connect(ctx context.Context, databaseURL string, logSQL bool) (*gorm.DB, error) {
	logLevel := logger.Warn // por padrão, só avisos (ex.: queries lentas) e erros
	if logSQL {
		logLevel = logger.Info // mostra todos os SQLs
	}

	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{
		Logger: logger.NewSlogLogger(slog.Default(), logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logLevel,
			IgnoreRecordNotFoundError: true, // "não encontrado" é esperado (vira 404), não é erro
			// Mostra o SQL como ele é enviado de verdade: com $1, $2... no lugar dos valores.
			// Sem isso, o log "encaixa" os valores no texto só para exibir, o que dá a falsa
			// impressão de concatenação e ainda grava dados dos usuários no log.
			ParameterizedQueries: true,
		}),
		// O Postgres guarda datas com precisão de microssegundos. Arredondar aqui
		// faz o created_at devolvido no POST ser igual ao que o GET lê depois.
		NowFunc: func() time.Time {
			return time.Now().UTC().Truncate(time.Microsecond)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("conectar ao banco: %w", err)
	}

	if err := Ping(ctx, db); err != nil {
		return nil, err
	}
	return db, nil
}

// Ping verifica se o banco está respondendo. É usado também pelo /health.
func Ping(ctx context.Context, db *gorm.DB) error {
	sqlDB, err := db.DB() // o *sql.DB da biblioteca padrão que o GORM usa por baixo
	if err != nil {
		return fmt.Errorf("obter conexão: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("banco não respondeu: %w", err)
	}
	return nil
}

// Close fecha todas as conexões do pool.
func Close(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Migrate cria ou atualiza as tabelas dos models informados (AutoMigrate).
//
// Os models chegam como parâmetro (`models ...any`) para este pacote não precisar
// importar o pacote task, o que criaria um ciclo de imports (task → database → task).
//
// O AutoMigrate cria tabelas, colunas e índices que faltam, mas NUNCA apaga nem
// renomeia colunas. Em produção, muitos times preferem migrations versionadas
// (goose, golang-migrate) para ter controle exato do que muda no banco.
func Migrate(db *gorm.DB, models ...any) error {
	if err := db.AutoMigrate(models...); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	return nil
}
