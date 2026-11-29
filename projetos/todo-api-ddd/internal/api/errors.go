package api

import (
	"errors"
	"log/slog"
	"net/http"

	"todo/internal/domain/task"
)

// respondError traduz os erros do domínio em status HTTP.
//
// É o único lugar da API que conhece a relação "erro de negócio → status code".
// Uma regra nova no domínio pede só uma linha nova aqui.
func respondError(response http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, task.ErrNotFound):
		writeError(response, http.StatusNotFound, err.Error()) // 404

	case errors.Is(err, task.ErrTitleRequired), errors.Is(err, task.ErrTitleTooLong):
		writeError(response, http.StatusBadRequest, err.Error()) // 400: dado inválido

	case errors.Is(err, task.ErrCompletedTaskCannotBeRenamed):
		writeError(response, http.StatusConflict, err.Error()) // 409: conflita com o estado atual

	default:
		// Erro inesperado: registra o detalhe no log e devolve uma mensagem genérica
		slog.Error("erro inesperado", "err", err)
		writeError(response, http.StatusInternalServerError, "erro interno")
	}
}
