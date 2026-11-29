package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"todo/internal/domain/task"
)

// Testes dos casos de uso: rápidos e sem banco, graças a um repositório falso.
// É o ganho prático de o TaskService depender de uma interface (task.Repository).

// fakeRepository é um repositório em memória usado só por estes testes. Como fica
// num arquivo _test.go, ele não entra no binário da API.
type fakeRepository struct {
	tasks  map[int64]*task.Task
	nextID int64
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{tasks: make(map[int64]*task.Task), nextID: 1}
}

// copyOf devolve uma cópia da tarefa, como um banco faria: quem busca uma tarefa e a
// altera não muda o que está salvo até chamar Update.
func copyOf(source *task.Task, id int64) *task.Task {
	completedAt, _ := source.CompletedAt()
	return task.Restore(id, source.Title().String(), source.Done(), source.CreatedAt(), completedAt)
}

func (repository *fakeRepository) List(_ context.Context) ([]*task.Task, error) {
	ids := make([]int64, 0, len(repository.tasks))
	for id := range repository.tasks {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	tasks := make([]*task.Task, 0, len(ids))
	for _, id := range ids {
		tasks = append(tasks, copyOf(repository.tasks[id], id))
	}
	return tasks, nil
}

func (repository *fakeRepository) Get(_ context.Context, id int64) (*task.Task, error) {
	stored, exists := repository.tasks[id]
	if !exists {
		return nil, task.ErrNotFound
	}
	return copyOf(stored, id), nil
}

func (repository *fakeRepository) Create(_ context.Context, newTask *task.Task) (*task.Task, error) {
	id := repository.nextID
	repository.nextID++
	repository.tasks[id] = copyOf(newTask, id)
	return copyOf(newTask, id), nil
}

func (repository *fakeRepository) Update(_ context.Context, changedTask *task.Task) error {
	if _, exists := repository.tasks[changedTask.ID()]; !exists {
		return task.ErrNotFound
	}
	repository.tasks[changedTask.ID()] = copyOf(changedTask, changedTask.ID())
	return nil
}

func (repository *fakeRepository) Delete(_ context.Context, id int64) error {
	if _, exists := repository.tasks[id]; !exists {
		return task.ErrNotFound
	}
	delete(repository.tasks, id)
	return nil
}

// O compilador confere que o fake satisfaz a interface do domínio.
var _ task.Repository = (*fakeRepository)(nil)

var fixedNow = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func newTestService() (*TaskService, *fakeRepository) {
	repository := newFakeRepository()
	clock := func() time.Time { return fixedNow } // o "agora" é sempre o mesmo nos testes
	return NewTaskService(repository, clock), repository
}

func pointerTo[T any](value T) *T { return &value }

func TestCreateTaskValidatesTitle(test *testing.T) {
	service, repository := newTestService()

	if _, err := service.CreateTask(test.Context(), "   "); !errors.Is(err, task.ErrTitleRequired) {
		test.Fatalf("erro %v, esperado ErrTitleRequired", err)
	}
	if len(repository.tasks) != 0 {
		test.Error("um título inválido não deveria salvar nada")
	}
}

func TestCreateTaskUsesClock(test *testing.T) {
	service, _ := newTestService()

	created, err := service.CreateTask(test.Context(), "  Estudar Go  ")
	if err != nil {
		test.Fatalf("CreateTask: %v", err)
	}
	if created.ID() != 1 || created.Title().String() != "Estudar Go" || !created.CreatedAt().Equal(fixedNow) {
		test.Errorf("tarefa criada inesperada: id=%d title=%q createdAt=%v",
			created.ID(), created.Title(), created.CreatedAt())
	}
}

func TestUpdateTaskCompletesAndReopens(test *testing.T) {
	service, _ := newTestService()
	created, _ := service.CreateTask(test.Context(), "Estudar Go")

	completed, err := service.UpdateTask(test.Context(), created.ID(), UpdateTaskInput{Done: pointerTo(true)})
	if err != nil {
		test.Fatalf("concluir: %v", err)
	}
	if when, ok := completed.CompletedAt(); !ok || !when.Equal(fixedNow) {
		test.Errorf("completedAt = %v, esperado %v", when, fixedNow)
	}

	reopened, err := service.UpdateTask(test.Context(), created.ID(), UpdateTaskInput{Done: pointerTo(false)})
	if err != nil {
		test.Fatalf("reabrir: %v", err)
	}
	if _, ok := reopened.CompletedAt(); reopened.Done() || ok {
		test.Error("depois de reabrir, a tarefa deveria estar pendente e sem data de conclusão")
	}
}

func TestUpdateTaskCannotRenameCompletedTask(test *testing.T) {
	service, repository := newTestService()
	created, _ := service.CreateTask(test.Context(), "Estudar Go")
	_, _ = service.UpdateTask(test.Context(), created.ID(), UpdateTaskInput{Done: pointerTo(true)})

	_, err := service.UpdateTask(test.Context(), created.ID(), UpdateTaskInput{Title: pointerTo("Outro")})
	if !errors.Is(err, task.ErrCompletedTaskCannotBeRenamed) {
		test.Fatalf("erro %v, esperado ErrCompletedTaskCannotBeRenamed", err)
	}
	if saved := repository.tasks[created.ID()]; saved.Title().String() != "Estudar Go" {
		test.Errorf("o título salvo mudou para %q mesmo com o erro", saved.Title())
	}
}

func TestUpdateTaskReopensBeforeRenaming(test *testing.T) {
	service, _ := newTestService()
	created, _ := service.CreateTask(test.Context(), "Estudar Go")
	_, _ = service.UpdateTask(test.Context(), created.ID(), UpdateTaskInput{Done: pointerTo(true)})

	updated, err := service.UpdateTask(test.Context(), created.ID(),
		UpdateTaskInput{Title: pointerTo("Estudar Go de novo"), Done: pointerTo(false)})
	if err != nil {
		test.Fatalf("reabrir e renomear juntos deveria funcionar: %v", err)
	}
	if updated.Done() || updated.Title().String() != "Estudar Go de novo" {
		test.Errorf("tarefa inesperada: done=%t title=%q", updated.Done(), updated.Title())
	}
}

func TestUpdateTaskNotFound(test *testing.T) {
	service, _ := newTestService()

	_, err := service.UpdateTask(test.Context(), 99, UpdateTaskInput{Done: pointerTo(true)})
	if !errors.Is(err, task.ErrNotFound) {
		test.Errorf("erro %v, esperado ErrNotFound", err)
	}
}
