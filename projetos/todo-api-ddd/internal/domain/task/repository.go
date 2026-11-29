package task

import "context"

// Repository é a PORTA DE SAÍDA do domínio: descreve COMO as tarefas são guardadas
// e buscadas, sem dizer ONDE. Quem implementa é o adaptador internal/postgres.
//
// No DDD, o contrato do repositório pertence ao domínio. Isso continua coerente com
// a regra do Go de que a interface fica com quem a usa, e não com quem a implementa:
// ela está aqui, é usada pela camada app, e o pacote postgres só a satisfaz.
type Repository interface {
	// List devolve todas as tarefas, ordenadas por ID.
	List(ctx context.Context) ([]*Task, error)

	// Get devolve a tarefa com o ID informado, ou ErrNotFound.
	Get(ctx context.Context, id int64) (*Task, error)

	// Create salva uma tarefa nova e a devolve já com o ID gerado.
	Create(ctx context.Context, newTask *Task) (*Task, error)

	// Update salva as mudanças de uma tarefa existente, ou devolve ErrNotFound.
	Update(ctx context.Context, changedTask *Task) error

	// Delete remove a tarefa com o ID informado, ou devolve ErrNotFound.
	Delete(ctx context.Context, id int64) error
}
