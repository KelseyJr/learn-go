package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"todo/internal/app"
	"todo/internal/postgres"
)

// Testes de ponta a ponta: HTTP → caso de uso → domínio → Postgres (banco todo_test).
// Sem TEST_DATABASE_URL, eles são pulados. Para rodar: make todo-ddd-test

// newServer monta a aplicação inteira, como o main.go faz, mas com o banco de teste.
func newServer(test *testing.T) http.Handler {
	test.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		test.Skip("TEST_DATABASE_URL não definida: pulando testes com Postgres")
	}

	db, err := postgres.Connect(test.Context(), databaseURL, false)
	if err != nil {
		test.Fatalf("conectar ao banco de teste: %v", err)
	}
	test.Cleanup(func() { _ = postgres.Close(db) })

	if err := postgres.Migrate(db); err != nil {
		test.Fatalf("migrate: %v", err)
	}
	if err := db.Exec(`TRUNCATE tasks RESTART IDENTITY`).Error; err != nil {
		test.Fatalf("limpar tabela: %v", err)
	}

	clock := func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }
	service := app.NewTaskService(postgres.NewTaskRepository(db), clock)
	return NewRouter(service, func(context.Context) error { return nil })
}

// send executa uma requisição direto no roteador, sem abrir porta de rede (≈ supertest).
func send(test *testing.T, server http.Handler, method, path, body string) *httptest.ResponseRecorder {
	test.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	return response
}

func decode(test *testing.T, response *httptest.ResponseRecorder) taskResponse {
	test.Helper()
	var output taskResponse
	if err := json.Unmarshal(response.Body.Bytes(), &output); err != nil {
		test.Fatalf("resposta não é JSON válido: %v (corpo: %s)", err, response.Body.String())
	}
	return output
}

func TestCreateAndGet(test *testing.T) {
	server := newServer(test)

	response := send(test, server, "POST", "/tasks", `{"title": "  Estudar Go  "}`)
	if response.Code != http.StatusCreated {
		test.Fatalf("POST /tasks: status %d (corpo: %s)", response.Code, response.Body.String())
	}
	created := decode(test, response)
	if created.ID != 1 || created.Title != "Estudar Go" || created.Done || created.CompletedAt != nil {
		test.Fatalf("tarefa criada inesperada: %+v", created)
	}

	if found := decode(test, send(test, server, "GET", "/tasks/1", "")); found.Title != "Estudar Go" {
		test.Errorf("GET /tasks/1: título %q", found.Title)
	}
}

func TestListStartsAsEmptyArray(test *testing.T) {
	response := send(test, newServer(test), "GET", "/tasks", "")
	if body := strings.TrimSpace(response.Body.String()); body != "[]" {
		test.Errorf("GET /tasks sem tarefas: corpo %s, esperado []", body)
	}
}

func TestCompleteSetsCompletedAtAndReopenClearsIt(test *testing.T) {
	server := newServer(test)
	send(test, server, "POST", "/tasks", `{"title": "Estudar Go"}`)

	completed := decode(test, send(test, server, "PATCH", "/tasks/1", `{"done": true}`))
	if !completed.Done || completed.CompletedAt == nil {
		test.Fatalf("depois de concluir: %+v (esperado done=true e completed_at preenchido)", completed)
	}

	reopened := decode(test, send(test, server, "PATCH", "/tasks/1", `{"done": false}`))
	if reopened.Done || reopened.CompletedAt != nil {
		test.Errorf("depois de reabrir: %+v (esperado done=false e completed_at null)", reopened)
	}
}

func TestCannotRenameCompletedTask(test *testing.T) {
	server := newServer(test)
	send(test, server, "POST", "/tasks", `{"title": "Estudar Go"}`)
	send(test, server, "PATCH", "/tasks/1", `{"done": true}`)

	response := send(test, server, "PATCH", "/tasks/1", `{"title": "Outro título"}`)
	if response.Code != http.StatusConflict {
		test.Errorf("renomear tarefa concluída: status %d, esperado 409 (corpo: %s)",
			response.Code, response.Body.String())
	}
}

func TestDelete(test *testing.T) {
	server := newServer(test)
	send(test, server, "POST", "/tasks", `{"title": "Apagar"}`)

	if response := send(test, server, "DELETE", "/tasks/1", ""); response.Code != http.StatusNoContent {
		test.Fatalf("DELETE /tasks/1: status %d, esperado 204", response.Code)
	}
	if response := send(test, server, "GET", "/tasks/1", ""); response.Code != http.StatusNotFound {
		test.Errorf("GET depois do DELETE: status %d, esperado 404", response.Code)
	}
}

func TestErrors(test *testing.T) {
	tooLong := `{"title": "` + strings.Repeat("a", 201) + `"}`

	testCases := []struct {
		name         string
		method, path string
		body         string
		wantStatus   int
	}{
		{"título vazio", "POST", "/tasks", `{"title": ""}`, http.StatusBadRequest},
		{"título só com espaços", "POST", "/tasks", `{"title": "   "}`, http.StatusBadRequest},
		{"título longo demais", "POST", "/tasks", tooLong, http.StatusBadRequest},
		{"JSON malformado", "POST", "/tasks", `{"title":`, http.StatusBadRequest},
		{"campo desconhecido", "POST", "/tasks", `{"titulo": "x"}`, http.StatusBadRequest},
		{"id não numérico", "GET", "/tasks/abc", "", http.StatusBadRequest},
		{"tarefa inexistente", "GET", "/tasks/99", "", http.StatusNotFound},
		{"PATCH em inexistente", "PATCH", "/tasks/99", `{"done": true}`, http.StatusNotFound},
		{"DELETE em inexistente", "DELETE", "/tasks/99", "", http.StatusNotFound},
		{"método não permitido", "PUT", "/tasks/1", "", http.StatusMethodNotAllowed},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			response := send(test, newServer(test), testCase.method, testCase.path, testCase.body)
			if response.Code != testCase.wantStatus {
				test.Errorf("%s %s: status %d, esperado %d (corpo: %s)",
					testCase.method, testCase.path, response.Code, testCase.wantStatus, response.Body.String())
			}
		})
	}
}
