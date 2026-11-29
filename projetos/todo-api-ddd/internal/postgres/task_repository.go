package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"todo/internal/domain/task"
)

// taskRecord é o MODELO DE PERSISTÊNCIA: o formato da tabela no banco.
//
// Ele é separado da entidade task.Task de propósito. O GORM precisa de campos
// exportados com tags, e a entidade tem campos privados, protegidos pelas regras.
// Assim o domínio não sabe que o GORM existe. O custo é converter de um para o
// outro (toRecord e toDomain).
type taskRecord struct {
	ID        int64     `gorm:"primaryKey"`
	Title     string    `gorm:"not null"`
	Done      bool      `gorm:"not null;default:false"`
	CreatedAt time.Time `gorm:"not null;autoCreateTime:false"` // a data vem do domínio, não do GORM
	// Ponteiro porque a coluna aceita NULL: nil = tarefa não concluída
	CompletedAt *time.Time
}

// TableName define o nome da tabela. Sem ele, o GORM usaria "task_records".
//
// O receiver não tem nome porque não é usado: Go permite omiti-lo nesse caso.
func (taskRecord) TableName() string {
	return "tasks"
}

// toRecord converte a entidade do domínio para o formato da tabela.
func toRecord(source *task.Task) taskRecord {
	record := taskRecord{
		ID:        source.ID(),
		Title:     source.Title().String(),
		Done:      source.Done(),
		CreatedAt: source.CreatedAt(),
	}
	if completedAt, completed := source.CompletedAt(); completed {
		record.CompletedAt = &completedAt
	}
	return record
}

// toDomain converte uma linha da tabela de volta para a entidade do domínio.
func (record taskRecord) toDomain() *task.Task {
	var completedAt time.Time // zero value = não concluída
	if record.CompletedAt != nil {
		completedAt = *record.CompletedAt
	}
	return task.Restore(record.ID, record.Title, record.Done, record.CreatedAt, completedAt)
}

// TaskRepository implementa task.Repository usando o GORM.
type TaskRepository struct {
	db *gorm.DB
}

// O compilador confere que o TaskRepository satisfaz a interface do domínio:
// se faltar algum método, esta linha não compila.
var _ task.Repository = (*TaskRepository)(nil)

// NewTaskRepository cria o repositório usando a conexão informada.
func NewTaskRepository(db *gorm.DB) *TaskRepository {
	return &TaskRepository{db: db}
}

// List devolve todas as tarefas, ordenadas por ID.
func (repository *TaskRepository) List(ctx context.Context) ([]*task.Task, error) {
	var records []taskRecord
	if err := repository.db.WithContext(ctx).Order("id").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("listar tarefas: %w", err)
	}

	tasks := make([]*task.Task, 0, len(records)) // [] em vez de nil
	for _, record := range records {
		tasks = append(tasks, record.toDomain())
	}
	return tasks, nil
}

// Get devolve a tarefa com o ID informado, ou task.ErrNotFound.
func (repository *TaskRepository) Get(ctx context.Context, id int64) (*task.Task, error) {
	var record taskRecord
	err := repository.db.WithContext(ctx).First(&record, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, task.ErrNotFound // traduz o erro do GORM para o erro do domínio
	}
	if err != nil {
		return nil, fmt.Errorf("buscar tarefa %d: %w", id, err)
	}
	return record.toDomain(), nil
}

// Create salva uma tarefa nova e a devolve já com o ID gerado pelo banco.
func (repository *TaskRepository) Create(ctx context.Context, newTask *task.Task) (*task.Task, error) {
	record := toRecord(newTask)
	if err := repository.db.WithContext(ctx).Create(&record).Error; err != nil {
		return nil, fmt.Errorf("criar tarefa: %w", err)
	}
	return record.toDomain(), nil // o record agora tem o ID preenchido pelo banco
}

// Update salva as mudanças de uma tarefa existente, ou devolve task.ErrNotFound.
func (repository *TaskRepository) Update(ctx context.Context, changedTask *task.Task) error {
	record := toRecord(changedTask)

	// O Select força a gravação dos campos mesmo com zero value
	// (done = false, completed_at = NULL); sem ele, o GORM os ignoraria.
	result := repository.db.WithContext(ctx).
		Model(&taskRecord{ID: record.ID}).
		Select("title", "done", "completed_at").
		Updates(record)

	if result.Error != nil {
		return fmt.Errorf("atualizar tarefa %d: %w", record.ID, result.Error)
	}
	if result.RowsAffected == 0 {
		return task.ErrNotFound
	}
	return nil
}

// Delete remove a tarefa com o ID informado, ou devolve task.ErrNotFound.
func (repository *TaskRepository) Delete(ctx context.Context, id int64) error {
	result := repository.db.WithContext(ctx).Delete(&taskRecord{}, id)
	if result.Error != nil {
		return fmt.Errorf("remover tarefa %d: %w", id, result.Error)
	}
	if result.RowsAffected == 0 {
		return task.ErrNotFound
	}
	return nil
}
