// Package postgres é um ADAPTADOR DE SAÍDA (infraestrutura): implementa o
// task.Repository do domínio usando Postgres e GORM.
//
// É o único pacote do projeto que conhece o GORM. Trocar de banco ou de biblioteca
// significa reescrever este pacote, sem tocar no domínio, nos casos de uso ou na API.
package postgres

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
// Com logSQL = true, todo SQL gerado pelo GORM aparece no log.
func Connect(ctx context.Context, databaseURL string, logSQL bool) (*gorm.DB, error) {
	logLevel := logger.Warn
	if logSQL {
		logLevel = logger.Info
	}

	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{
		Logger: logger.NewSlogLogger(slog.Default(), logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logLevel,
			IgnoreRecordNotFoundError: true, // "não encontrado" é esperado (vira 404), não é erro
			ParameterizedQueries:      true, // mostra $1, $2... em vez dos valores, como o SQL é enviado
		}),
	})
	if err != nil {
		return nil, fmt.Errorf("conectar ao banco: %w", err)
	}

	if err := Ping(ctx, db); err != nil {
		return nil, err
	}
	return db, nil
}

// Ping verifica se o banco está respondendo.
func Ping(ctx context.Context, db *gorm.DB) error {
	sqlDB, err := db.DB()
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

// Migrate cria ou atualiza as tabelas a partir dos modelos de persistência deste pacote.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&taskRecord{}); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	return nil
}
