package task

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore guarda as tarefas no Postgres.
//
// Ele tem exatamente os mesmos métodos do MemoryStore, então também satisfaz a
// interface Store. Por isso o handler.go não precisou mudar nada para usá-lo.
//
// Não há mutex aqui: quem controla o acesso simultâneo é o próprio Postgres,
// e o pool de conexões é seguro para várias goroutines ao mesmo tempo.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore cria um PostgresStore que usa o pool de conexões informado.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// taskColumns lista as colunas na mesma ordem em que scanTask as lê.
const taskColumns = `id, title, done, created_at`

// scanTask lê uma linha do banco para uma Task.
//
// pgx.Row é uma interface com um único método, Scan. Tanto o resultado de
// QueryRow quanto as linhas de Query têm esse método, então os dois servem aqui.
func scanTask(row pgx.Row) (Task, error) {
	var task Task
	// Scan copia cada coluna para um campo. Recebe ponteiros (&) para conseguir preenchê-los.
	err := row.Scan(&task.ID, &task.Title, &task.Done, &task.CreatedAt)
	return task, err
}

// List devolve todas as tarefas, ordenadas por ID.
//
// Agora o ctx é usado de verdade: se o cliente desconectar, a query é cancelada no banco.
func (store *PostgresStore) List(ctx context.Context) ([]Task, error) {
	rows, err := store.pool.Query(ctx, `SELECT `+taskColumns+` FROM tasks ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("listar tarefas: %w", err)
	}
	defer rows.Close() // devolve a conexão ao pool

	tasks := make([]Task, 0) // lista vazia ([]) em vez de nil, que viraria null no JSON
	for rows.Next() {        // ≈ for (const row of result.rows)
		task, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("ler tarefa: %w", err)
		}
		tasks = append(tasks, task)
	}
	// rows.Err informa erros que aconteceram no meio da leitura (ex.: conexão caiu)
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar tarefas: %w", err)
	}
	return tasks, nil
}

// Get devolve a tarefa com o ID informado, ou ErrNotFound se ela não existir.
func (store *PostgresStore) Get(ctx context.Context, id int64) (Task, error) {
	// $1 é um parâmetro: o valor viaja separado do SQL, o que impede SQL injection
	// (igual ao node-postgres: pool.query("... WHERE id = $1", [id]))
	row := store.pool.QueryRow(ctx, `SELECT `+taskColumns+` FROM tasks WHERE id = $1`, id)

	task, err := scanTask(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrNotFound // traduz o erro do banco para o erro do domínio
	}
	if err != nil {
		return Task{}, fmt.Errorf("buscar tarefa %d: %w", id, err)
	}
	return task, nil
}

// Create salva uma nova tarefa e a devolve com o ID e a data gerados pelo banco.
func (store *PostgresStore) Create(ctx context.Context, title string) (Task, error) {
	// RETURNING devolve a linha inserida, já com o id e o created_at preenchidos pelo banco
	row := store.pool.QueryRow(ctx,
		`INSERT INTO tasks (title) VALUES ($1) RETURNING `+taskColumns, title)

	task, err := scanTask(row)
	if err != nil {
		return Task{}, fmt.Errorf("criar tarefa: %w", err)
	}
	return task, nil
}

// Update grava o título e o status da tarefa recebida (identificada pelo ID).
// Devolve ErrNotFound se a tarefa não existir.
func (store *PostgresStore) Update(ctx context.Context, task Task) (Task, error) {
	row := store.pool.QueryRow(ctx,
		`UPDATE tasks SET title = $2, done = $3 WHERE id = $1 RETURNING `+taskColumns,
		task.ID, task.Title, task.Done)

	updated, err := scanTask(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrNotFound // nenhuma linha com esse ID foi atualizada
	}
	if err != nil {
		return Task{}, fmt.Errorf("atualizar tarefa %d: %w", task.ID, err)
	}
	return updated, nil
}

// Delete remove a tarefa com o ID informado, ou devolve ErrNotFound se ela não existir.
func (store *PostgresStore) Delete(ctx context.Context, id int64) error {
	// Exec é para comandos que não devolvem linhas (INSERT/UPDATE/DELETE sem RETURNING)
	result, err := store.pool.Exec(ctx, `DELETE FROM tasks WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("remover tarefa %d: %w", id, err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
