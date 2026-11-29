package api

import (
	"time"

	"todo/internal/domain/task"
)

// DTOs (Data Transfer Objects): o formato do JSON que entra e sai da API.
//
// A entidade do domínio não tem tags json nem campos exportados: quem decide o
// formato da resposta é a camada HTTP. Assim dá para mudar o JSON sem mexer nas
// regras de negócio, e vice-versa.

// createTaskRequest é o corpo esperado no POST /tasks.
type createTaskRequest struct {
	Title string `json:"title"`
}

// updateTaskRequest é o corpo esperado no PATCH /tasks/{id}.
// Ponteiros tornam os campos opcionais: nil = "não enviado".
type updateTaskRequest struct {
	Title *string `json:"title"`
	Done  *bool   `json:"done"`
}

// taskResponse é o formato JSON de uma tarefa.
type taskResponse struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Done        bool       `json:"done"`
	CreatedAt   time.Time  `json:"created_at"`
	CompletedAt *time.Time `json:"completed_at"` // nil vira null no JSON
}

// newTaskResponse converte a entidade para o formato JSON.
func newTaskResponse(source *task.Task) taskResponse {
	output := taskResponse{
		ID:        source.ID(),
		Title:     source.Title().String(),
		Done:      source.Done(),
		CreatedAt: source.CreatedAt(),
	}
	if completedAt, completed := source.CompletedAt(); completed {
		output.CompletedAt = &completedAt
	}
	return output
}

// newTaskResponses converte uma lista de entidades. Começa com make para que uma
// lista vazia vire [] no JSON, e não null.
func newTaskResponses(sources []*task.Task) []taskResponse {
	outputs := make([]taskResponse, 0, len(sources))
	for _, source := range sources {
		outputs = append(outputs, newTaskResponse(source))
	}
	return outputs
}
