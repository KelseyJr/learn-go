package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"todo/internal/app"
	"todo/internal/domain/task"
)

// TaskService é o que a camada HTTP precisa da aplicação, declarado aqui, por
// quem usa (o "I" do SOLID: só os métodos que o handler chama).
// O *app.TaskService satisfaz esta interface.
type TaskService interface {
	ListTasks(ctx context.Context) ([]*task.Task, error)
	GetTask(ctx context.Context, id int64) (*task.Task, error)
	CreateTask(ctx context.Context, title string) (*task.Task, error)
	UpdateTask(ctx context.Context, id int64, input app.UpdateTaskInput) (*task.Task, error)
	DeleteTask(ctx context.Context, id int64) error
}

// TaskHandler traduz HTTP para os casos de uso de tarefas (≈ controller no Express).
//
// Compare com o handler do todo-api-postgres: aqui não há validação de título nem
// regra nenhuma. Ele só lê a requisição, chama o caso de uso e escreve a resposta.
type TaskHandler struct {
	service TaskService
}

// NewTaskHandler cria o handler usando o serviço informado.
func NewTaskHandler(service TaskService) *TaskHandler {
	return &TaskHandler{service: service}
}

// RegisterRoutes associa cada rota a um método.
func (handler *TaskHandler) RegisterRoutes(router *http.ServeMux) {
	router.HandleFunc("GET /tasks", handler.list)
	router.HandleFunc("POST /tasks", handler.create)
	router.HandleFunc("GET /tasks/{id}", handler.get)
	router.HandleFunc("PATCH /tasks/{id}", handler.update)
	router.HandleFunc("DELETE /tasks/{id}", handler.remove)
}

// list responde GET /tasks com todas as tarefas.
func (handler *TaskHandler) list(response http.ResponseWriter, request *http.Request) {
	tasks, err := handler.service.ListTasks(request.Context())
	if err != nil {
		respondError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, newTaskResponses(tasks))
}

// get responde GET /tasks/{id} com uma tarefa.
func (handler *TaskHandler) get(response http.ResponseWriter, request *http.Request) {
	id, err := parseID(request)
	if err != nil {
		writeError(response, http.StatusBadRequest, err.Error())
		return
	}

	found, err := handler.service.GetTask(request.Context(), id)
	if err != nil {
		respondError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, newTaskResponse(found))
}

// create responde POST /tasks com a tarefa criada (201).
func (handler *TaskHandler) create(response http.ResponseWriter, request *http.Request) {
	var body createTaskRequest
	if err := decodeJSON(response, request, &body); err != nil {
		writeError(response, http.StatusBadRequest, err.Error())
		return
	}

	created, err := handler.service.CreateTask(request.Context(), body.Title)
	if err != nil {
		respondError(response, err) // título inválido vira 400 lá no respondError
		return
	}
	writeJSON(response, http.StatusCreated, newTaskResponse(created))
}

// update responde PATCH /tasks/{id}: aplica só os campos enviados no corpo.
func (handler *TaskHandler) update(response http.ResponseWriter, request *http.Request) {
	id, err := parseID(request)
	if err != nil {
		writeError(response, http.StatusBadRequest, err.Error())
		return
	}

	var body updateTaskRequest
	if err := decodeJSON(response, request, &body); err != nil {
		writeError(response, http.StatusBadRequest, err.Error())
		return
	}

	input := app.UpdateTaskInput{Title: body.Title, Done: body.Done}
	updated, err := handler.service.UpdateTask(request.Context(), id, input)
	if err != nil {
		respondError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, newTaskResponse(updated))
}

// remove responde DELETE /tasks/{id} com 204 (sucesso, sem corpo).
func (handler *TaskHandler) remove(response http.ResponseWriter, request *http.Request) {
	id, err := parseID(request)
	if err != nil {
		writeError(response, http.StatusBadRequest, err.Error())
		return
	}

	if err := handler.service.DeleteTask(request.Context(), id); err != nil {
		respondError(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// parseID lê o {id} da URL (≈ req.params.id) e converte para número.
func parseID(request *http.Request) (int64, error) {
	id, err := strconv.ParseInt(request.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, errors.New("id inválido")
	}
	return id, nil
}
