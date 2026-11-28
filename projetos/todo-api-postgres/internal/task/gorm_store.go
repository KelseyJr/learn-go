package task

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// GormStore guarda as tarefas no Postgres usando o GORM.
//
// Ele tem os mesmos métodos do MemoryStore, então também satisfaz a interface
// Store. Por isso o handler.go não precisou mudar nada para usá-lo.
//
// O GORM gera o SQL a partir dos métodos encadeados e das convenções do model
// (veja model.go). Os comentários mostram o SQL que cada chamada gera; para ver
// os SQLs reais, rode a API com LOG_SQL=true (o compose.yml já faz isso).
//
// Segurança: o GORM sempre envia os valores como parâmetros ($1, $2...), então
// não há SQL injection. A exceção é montar strings de SQL com dados do usuário,
// como db.Where("title = '" + title + "'") ou db.Order(valorDoUsuario).
type GormStore struct {
	db *gorm.DB
}

// NewGormStore cria um GormStore que usa a conexão informada.
func NewGormStore(db *gorm.DB) *GormStore {
	return &GormStore{db: db}
}

// List devolve todas as tarefas, ordenadas por ID.
//
// WithContext repassa o ctx: se o cliente desconectar, a query é cancelada no banco.
func (store *GormStore) List(ctx context.Context) ([]Task, error) {
	tasks := make([]Task, 0) // lista vazia ([]) em vez de nil, que viraria null no JSON

	// SELECT * FROM "tasks" ORDER BY id
	err := store.db.WithContext(ctx).Order("id").Find(&tasks).Error
	if err != nil {
		return nil, fmt.Errorf("listar tarefas: %w", err)
	}
	return tasks, nil
}

// Get devolve a tarefa com o ID informado, ou ErrNotFound se ela não existir.
func (store *GormStore) Get(ctx context.Context, id int64) (Task, error) {
	var task Task

	// SELECT * FROM "tasks" WHERE "tasks"."id" = $1 ORDER BY "tasks"."id" LIMIT 1
	//
	// First(&task, id) é seguro porque id é um int64. Se o ID viesse como string do
	// usuário, o certo seria First(&task, "id = ?", valor): a documentação do GORM
	// avisa que passar uma string solta ali pode virar SQL injection.
	err := store.db.WithContext(ctx).First(&task, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Task{}, ErrNotFound // traduz o erro do GORM para o erro do domínio
	}
	if err != nil {
		return Task{}, fmt.Errorf("buscar tarefa %d: %w", id, err)
	}
	return task, nil
}

// Create salva uma nova tarefa e a devolve com o ID e a data preenchidos.
func (store *GormStore) Create(ctx context.Context, title string) (Task, error) {
	task := Task{Title: title}

	// INSERT INTO "tasks" ("title","done","created_at") VALUES ($1,$2,$3) RETURNING "id"
	//
	// Create recebe um ponteiro (&task) para preencher o ID gerado pelo banco
	// e o CreatedAt gerado pelo GORM na própria variável.
	if err := store.db.WithContext(ctx).Create(&task).Error; err != nil {
		return Task{}, fmt.Errorf("criar tarefa: %w", err)
	}
	return task, nil
}

// Update grava o título e o status da tarefa recebida (identificada pelo ID).
// Devolve ErrNotFound se a tarefa não existir.
func (store *GormStore) Update(ctx context.Context, task Task) (Task, error) {
	// UPDATE "tasks" SET "title"=$1,"done"=$2 WHERE "id" = $3
	//
	// ⚠️ Pegadinha clássica do GORM: Updates com uma struct IGNORA campos com zero
	// value. Sem o Select, marcar uma tarefa como não concluída (done = false)
	// simplesmente não seria salvo. O Select força a gravação desses campos.
	result := store.db.WithContext(ctx).
		Model(&task).
		Select("title", "done").
		Updates(task)

	if result.Error != nil {
		return Task{}, fmt.Errorf("atualizar tarefa %d: %w", task.ID, result.Error)
	}
	if result.RowsAffected == 0 {
		return Task{}, ErrNotFound // nenhuma linha com esse ID foi atualizada
	}
	return task, nil
}

// Delete remove a tarefa com o ID informado, ou devolve ErrNotFound se ela não existir.
func (store *GormStore) Delete(ctx context.Context, id int64) error {
	// DELETE FROM "tasks" WHERE "tasks"."id" = $1
	result := store.db.WithContext(ctx).Delete(&Task{}, id)

	if result.Error != nil {
		return fmt.Errorf("remover tarefa %d: %w", id, result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
