package task

import "errors"

// Erros do domínio. Cada camada de fora traduz esses erros para o que faz sentido
// para ela: a API, por exemplo, transforma ErrNotFound em 404 e
// ErrCompletedTaskCannotBeRenamed em 409.
var (
	ErrNotFound                     = errors.New("tarefa não encontrada")
	ErrTitleRequired                = errors.New("o título é obrigatório")
	ErrTitleTooLong                 = errors.New("o título deve ter no máximo 200 caracteres")
	ErrCompletedTaskCannotBeRenamed = errors.New("não é possível renomear uma tarefa concluída")
)
