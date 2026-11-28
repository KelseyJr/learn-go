package task

import (
	"errors"
	"os"
	"testing"

	"todo/internal/database"
)

// Testes de INTEGRAÇÃO: rodam contra um Postgres de verdade (o banco todo_test).
// Sem a variável TEST_DATABASE_URL, por exemplo rodando fora do Docker, eles são
// pulados. Para rodar: make todo-pg-test

// newTestStore conecta no banco de teste, cria a tabela e apaga os dados dos testes anteriores.
func newTestStore(test *testing.T) *GormStore {
	test.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		test.Skip("TEST_DATABASE_URL não definida: pulando testes com Postgres")
	}

	db, err := database.Connect(test.Context(), databaseURL, false)
	if err != nil {
		test.Fatalf("conectar ao banco de teste: %v", err)
	}
	// ≈ afterEach: fecha as conexões quando o teste terminar
	test.Cleanup(func() { _ = database.Close(db) })

	if err := database.Migrate(db, &Task{}); err != nil {
		test.Fatalf("migrate: %v", err)
	}
	// Cada teste começa com a tabela vazia e os IDs reiniciados em 1.
	// Exec roda um SQL escrito à mão: o GORM também permite isso quando precisa.
	if err := db.Exec(`TRUNCATE tasks RESTART IDENTITY`).Error; err != nil {
		test.Fatalf("limpar tabela: %v", err)
	}
	return NewGormStore(db)
}

// Estes testes são os mesmos da versão com pgx: o comportamento esperado do Store
// não mudou, só a implementação.

func TestGormStoreCRUD(test *testing.T) {
	store := newTestStore(test)
	ctx := test.Context() // context que é cancelado quando o teste termina

	created, err := store.Create(ctx, "Estudar Go")
	if err != nil {
		test.Fatalf("Create: %v", err)
	}
	if created.ID != 1 || created.Title != "Estudar Go" || created.Done || created.CreatedAt.IsZero() {
		test.Fatalf("Create devolveu uma tarefa inesperada: %+v", created)
	}

	found, err := store.Get(ctx, created.ID)
	if err != nil || found.Title != "Estudar Go" {
		test.Fatalf("Get: tarefa %+v, erro %v", found, err)
	}

	found.Done = true
	updated, err := store.Update(ctx, found)
	if err != nil || !updated.Done || updated.Title != "Estudar Go" {
		test.Fatalf("Update: tarefa %+v, erro %v", updated, err)
	}

	if _, err := store.Create(ctx, "Segunda tarefa"); err != nil {
		test.Fatalf("Create da segunda tarefa: %v", err)
	}
	tasks, err := store.List(ctx)
	if err != nil || len(tasks) != 2 || tasks[0].ID != 1 || tasks[1].ID != 2 {
		test.Fatalf("List: tarefas %+v, erro %v", tasks, err)
	}

	if err := store.Delete(ctx, created.ID); err != nil {
		test.Fatalf("Delete: %v", err)
	}
	if _, err := store.Get(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		test.Errorf("Get depois do Delete: erro %v, esperado ErrNotFound", err)
	}
}

func TestGormStoreNotFound(test *testing.T) {
	store := newTestStore(test)
	ctx := test.Context()

	if _, err := store.Get(ctx, 99); !errors.Is(err, ErrNotFound) {
		test.Errorf("Get(99): erro %v, esperado ErrNotFound", err)
	}
	if _, err := store.Update(ctx, Task{ID: 99, Title: "x"}); !errors.Is(err, ErrNotFound) {
		test.Errorf("Update(99): erro %v, esperado ErrNotFound", err)
	}
	if err := store.Delete(ctx, 99); !errors.Is(err, ErrNotFound) {
		test.Errorf("Delete(99): erro %v, esperado ErrNotFound", err)
	}
}

// Garante que o Select do Update funciona: sem ele, o GORM ignoraria done = false
// (zero value) e a tarefa continuaria marcada como concluída no banco.
func TestGormStoreUpdateSavesZeroValues(test *testing.T) {
	store := newTestStore(test)
	ctx := test.Context()

	task, err := store.Create(ctx, "Ir e voltar")
	if err != nil {
		test.Fatalf("Create: %v", err)
	}

	task.Done = true
	if _, err := store.Update(ctx, task); err != nil {
		test.Fatalf("Update para done=true: %v", err)
	}

	task.Done = false
	if _, err := store.Update(ctx, task); err != nil {
		test.Fatalf("Update para done=false: %v", err)
	}

	saved, err := store.Get(ctx, task.ID)
	if err != nil {
		test.Fatalf("Get: %v", err)
	}
	if saved.Done {
		test.Errorf("done=false não foi salvo: o banco ainda tem done=true")
	}
}

func TestGormStoreListEmpty(test *testing.T) {
	store := newTestStore(test)

	tasks, err := store.List(test.Context())
	if err != nil {
		test.Fatalf("List: %v", err)
	}
	// nil viraria null no JSON; a API precisa devolver []
	if tasks == nil || len(tasks) != 0 {
		test.Errorf("List sem tarefas: %#v, esperado uma lista vazia (não nil)", tasks)
	}
}
