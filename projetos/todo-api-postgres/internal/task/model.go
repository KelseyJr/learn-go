// Package task contém tudo sobre tarefas: o modelo, o armazenamento e as rotas HTTP.
//
// Organizar por funcionalidade (task, user, billing...) em vez de por camada
// (models/, controllers/, services/) é o mais comum em projetos Go.
package task

import (
	"errors"
	"time"
	"unicode/utf8"
)

// Task é o modelo da API e também a tabela do banco.
//
// Um mesmo campo pode ter várias struct tags, cada uma lida por uma biblioteca:
//   - json:"..." é lida pelo encoding/json: define o nome do campo no JSON
//   - gorm:"..." é lida pelo GORM: define como a coluna é criada no banco
//
// Convenções do GORM que dispensam configuração (≈ as convenções do Drizzle/Prisma):
//   - struct Task       → tabela "tasks" (plural, snake_case)
//   - campo ID          → chave primária com auto incremento
//   - campo CreatedAt   → preenchido automaticamente ao criar
//   - nomes CamelCase   → colunas snake_case (CreatedAt → created_at)
type Task struct {
	ID        int64     `json:"id" gorm:"primaryKey"`
	Title     string    `json:"title" gorm:"not null"`
	Done      bool      `json:"done" gorm:"not null;default:false"`
	CreatedAt time.Time `json:"created_at" gorm:"not null"`
}

// Erros "sentinela": valores fixos que quem chama compara com errors.Is
// para decidir o que fazer (por exemplo, responder 404 em vez de 500).
var (
	ErrNotFound      = errors.New("tarefa não encontrada")
	ErrTitleRequired = errors.New("o título é obrigatório")
	ErrTitleTooLong  = errors.New("o título deve ter no máximo 200 caracteres")
)

const maxTitleLength = 200

// ValidateTitle aplica as regras de negócio do título.
func ValidateTitle(title string) error {
	if title == "" {
		return ErrTitleRequired
	}
	// Conta caracteres, não bytes: len("ção") é 5, mas são 3 caracteres
	if utf8.RuneCountInString(title) > maxTitleLength {
		return ErrTitleTooLong
	}
	return nil
}
