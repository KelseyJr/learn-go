// Package app é a camada de APLICAÇÃO: os casos de uso do sistema.
//
// Um caso de uso orquestra o trabalho: busca no repositório, chama as regras da
// entidade e salva o resultado. As regras em si ficam no domínio; aqui só se
// decide a ORDEM dos passos.
package app

import (
	"context"
	"time"

	"todo/internal/domain/task"
)

// TaskService reúne os casos de uso de tarefas (o "application service" do DDD).
//
// Ele depende só do domínio: task.Repository é uma interface, então o TaskService
// não sabe se os dados estão no Postgres, na memória ou em outro lugar.
// É o "D" do SOLID: depender de abstrações, não de implementações.
type TaskService struct {
	repository task.Repository
	clock      func() time.Time // relógio injetado: nos testes, o horário é controlado
}

// NewTaskService cria o serviço. O clock é a função que informa "agora"
// (na API, uma versão do time.Now; nos testes, um horário fixo).
func NewTaskService(repository task.Repository, clock func() time.Time) *TaskService {
	return &TaskService{repository: repository, clock: clock}
}

// ListTasks devolve todas as tarefas.
func (service *TaskService) ListTasks(ctx context.Context) ([]*task.Task, error) {
	return service.repository.List(ctx)
}

// GetTask devolve uma tarefa, ou task.ErrNotFound.
func (service *TaskService) GetTask(ctx context.Context, id int64) (*task.Task, error) {
	return service.repository.Get(ctx, id)
}

// CreateTask valida o título, cria a tarefa e a salva.
func (service *TaskService) CreateTask(ctx context.Context, rawTitle string) (*task.Task, error) {
	title, err := task.NewTitle(rawTitle) // a validação é do domínio (value object)
	if err != nil {
		return nil, err
	}
	return service.repository.Create(ctx, task.New(title, service.clock()))
}

// UpdateTaskInput traz as mudanças pedidas. nil significa "não enviado".
type UpdateTaskInput struct {
	Title *string
	Done  *bool
}

// UpdateTask aplica as mudanças pedidas, respeitando as regras do domínio.
//
// A variável se chama `existing`, e não `task`, de propósito: um nome `task` aqui
// esconderia o pacote task, e task.NewTitle deixaria de funcionar nesta função.
func (service *TaskService) UpdateTask(ctx context.Context, id int64, input UpdateTaskInput) (*task.Task, error) {
	existing, err := service.repository.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	// A ordem importa por causa da regra "tarefa concluída não pode ser renomeada":
	//   - reabrir vem ANTES de renomear: {"done": false, "title": "novo"} numa tarefa
	//     concluída deve funcionar (reabre e depois renomeia);
	//   - concluir vem DEPOIS de renomear: {"title": "novo", "done": true} renomeia e conclui.
	if input.Done != nil && !*input.Done {
		existing.Reopen()
	}
	if input.Title != nil {
		title, err := task.NewTitle(*input.Title)
		if err != nil {
			return nil, err
		}
		if err := existing.Rename(title); err != nil {
			return nil, err
		}
	}
	if input.Done != nil && *input.Done {
		existing.Complete(service.clock())
	}

	if err := service.repository.Update(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

// DeleteTask remove uma tarefa, ou devolve task.ErrNotFound.
func (service *TaskService) DeleteTask(ctx context.Context, id int64) error {
	return service.repository.Delete(ctx, id)
}
