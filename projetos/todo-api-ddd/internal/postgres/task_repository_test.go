package postgres

import (
	"errors"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"

	"todo/internal/domain/task"
)

// Testes de INTEGRAÇÃO do repositório, contra um Postgres de verdade (banco todo_test).
// Sem TEST_DATABASE_URL, eles são pulados. Para rodar: make todo-ddd-test

// connectForTest conecta no banco de teste, cria a tabela e apaga os dados anteriores.
//
// Funções de arquivos _test.go só existem nos testes do próprio pacote: os testes
// da API (pacote api) não enxergam esta função e têm a sua própria preparação.
func connectForTest(test *testing.T) *gorm.DB {
	test.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		test.Skip("TEST_DATABASE_URL não definida: pulando testes com Postgres")
	}

	db, err := Connect(test.Context(), databaseURL, false)
	if err != nil {
		test.Fatalf("conectar ao banco de teste: %v", err)
	}
	test.Cleanup(func() { _ = Close(db) })

	if err := Migrate(db); err != nil {
		test.Fatalf("migrate: %v", err)
	}
	if err := db.Exec(`TRUNCATE tasks RESTART IDENTITY`).Error; err != nil {
		test.Fatalf("limpar tabela: %v", err)
	}
	return db
}

// O Postgres guarda datas com precisão de microssegundos
var now = time.Now().UTC().Truncate(time.Microsecond)

func newTask(test *testing.T, rawTitle string) *task.Task {
	test.Helper()
	title, err := task.NewTitle(rawTitle)
	if err != nil {
		test.Fatalf("NewTitle: %v", err)
	}
	return task.New(title, now)
}

func TestCreateAndGet(test *testing.T) {
	repository := NewTaskRepository(connectForTest(test))
	ctx := test.Context()

	created, err := repository.Create(ctx, newTask(test, "Estudar Go"))
	if err != nil {
		test.Fatalf("Create: %v", err)
	}
	if created.ID() != 1 {
		test.Fatalf("ID %d, esperado 1", created.ID())
	}

	found, err := repository.Get(ctx, created.ID())
	if err != nil {
		test.Fatalf("Get: %v", err)
	}
	if found.Title().String() != "Estudar Go" || found.Done() || !found.CreatedAt().Equal(now) {
		test.Errorf("tarefa lida do banco: title=%q done=%t createdAt=%v (esperado %v)",
			found.Title(), found.Done(), found.CreatedAt(), now)
	}
	if _, completed := found.CompletedAt(); completed {
		test.Error("tarefa nova não deveria ter completed_at")
	}
}

func TestUpdateSavesCompletionAndReopening(test *testing.T) {
	repository := NewTaskRepository(connectForTest(test))
	ctx := test.Context()
	created, _ := repository.Create(ctx, newTask(test, "Estudar Go"))

	completedAt := now.Add(time.Hour)
	created.Complete(completedAt)
	if err := repository.Update(ctx, created); err != nil {
		test.Fatalf("Update (concluir): %v", err)
	}
	found, _ := repository.Get(ctx, created.ID())
	if when, ok := found.CompletedAt(); !found.Done() || !ok || !when.Equal(completedAt) {
		test.Fatalf("depois de concluir: done=%t completedAt=%v", found.Done(), when)
	}

	found.Reopen()
	if err := repository.Update(ctx, found); err != nil {
		test.Fatalf("Update (reabrir): %v", err)
	}
	reopened, _ := repository.Get(ctx, created.ID())
	if _, ok := reopened.CompletedAt(); reopened.Done() || ok {
		test.Error("depois de reabrir, done deveria ser false e completed_at NULL no banco")
	}
}

func TestListIsOrderedAndNeverNil(test *testing.T) {
	repository := NewTaskRepository(connectForTest(test))
	ctx := test.Context()

	empty, err := repository.List(ctx)
	if err != nil || empty == nil || len(empty) != 0 {
		test.Fatalf("List vazio: %#v, erro %v (esperado lista vazia, não nil)", empty, err)
	}

	_, _ = repository.Create(ctx, newTask(test, "Primeira"))
	_, _ = repository.Create(ctx, newTask(test, "Segunda"))
	tasks, err := repository.List(ctx)
	if err != nil || len(tasks) != 2 || tasks[0].ID() != 1 || tasks[1].ID() != 2 {
		test.Errorf("List: %d tarefas, erro %v", len(tasks), err)
	}
}

func TestNotFound(test *testing.T) {
	repository := NewTaskRepository(connectForTest(test))
	ctx := test.Context()

	if _, err := repository.Get(ctx, 99); !errors.Is(err, task.ErrNotFound) {
		test.Errorf("Get(99): erro %v, esperado ErrNotFound", err)
	}
	missing := task.Restore(99, "Não existe", false, now, time.Time{})
	if err := repository.Update(ctx, missing); !errors.Is(err, task.ErrNotFound) {
		test.Errorf("Update(99): erro %v, esperado ErrNotFound", err)
	}
	if err := repository.Delete(ctx, 99); !errors.Is(err, task.ErrNotFound) {
		test.Errorf("Delete(99): erro %v, esperado ErrNotFound", err)
	}
}
