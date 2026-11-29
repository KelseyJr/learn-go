package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
)

// writeJSON escreve `value` como JSON com o status informado (≈ res.status(s).json(value)).
func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(status)
	if err := json.NewEncoder(response).Encode(value); err != nil {
		slog.Error("falha ao escrever JSON", "err", err)
	}
}

// writeError responde no formato {"error": "mensagem"}.
func writeError(response http.ResponseWriter, status int, message string) {
	writeJSON(response, status, map[string]string{"error": message})
}

// decodeJSON lê o corpo da requisição para dentro de `destination`, que precisa ser
// um ponteiro (≈ JSON.parse(req.body)).
func decodeJSON(response http.ResponseWriter, request *http.Request, destination any) error {
	request.Body = http.MaxBytesReader(response, request.Body, 1<<20) // limita o corpo a 1 MB

	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields() // rejeita campos que não existem na struct

	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("JSON inválido: %w", err)
	}
	return nil
}
