# TODO API com Postgres

A mesma API do [`todo-api`](../todo-api), agora salvando as tarefas no **Postgres**.
O objetivo é ver na prática o ganho da interface `Store`: **o `handler.go` não mudou
uma linha**. Entrou um `PostgresStore` com os mesmos métodos, e o `main.go` passou a usá-lo.

```bash
make todo-pg        # sobe API + Postgres em http://localhost:8080 (Ctrl+C para parar)
make todo-pg-test   # roda os testes, inclusive os de integração com o banco
make todo-pg-psql   # abre o psql para consultar o banco (com ele rodando)
make todo-pg-down   # desliga tudo (os dados continuam salvos no volume)
```

Os endpoints são os mesmos do `todo-api`:

```bash
curl -X POST localhost:8080/tasks -d '{"title": "Estudar Go"}'
curl localhost:8080/tasks
curl -X PATCH localhost:8080/tasks/1 -d '{"done": true}'
curl -X DELETE localhost:8080/tasks/1
```

Para conectar um cliente gráfico (DBeaver, TablePlus): `localhost:5432`, usuário,
senha e banco `todo`.

## O que mudou em relação ao `todo-api`

```
projetos/todo-api-postgres/
├── go.mod / go.sum                ← + dependência pgx (o driver do Postgres)
├── compose.yml                    ← NOVO: API + Postgres + serviço de testes
├── docker/postgres-init.sql       ← NOVO: cria o banco de testes (todo_test)
├── cmd/api/main.go                ← conecta no banco e usa o PostgresStore
└── internal/
    ├── database/                  ← NOVO
    │   ├── database.go            ←   Connect (pool) e Migrate (cria a tabela)
    │   └── schema.sql             ←   CREATE TABLE tasks
    ├── httpx/                     ← igual
    └── task/
        ├── model.go               ← igual
        ├── handler.go             ← igual (nem uma linha mudou)
        ├── handler_test.go        ← igual (continua usando o MemoryStore)
        ├── memory_store.go        ← igual (era store.go; agora só os testes usam)
        ├── postgres_store.go      ← NOVO: o mesmo CRUD, em SQL
        └── postgres_store_test.go ← NOVO: testes de integração com o banco
```

A troca de armazenamento no `main.go`:

```go
store := task.NewMemoryStore()       // antes
store := task.NewPostgresStore(pool) // agora
handler := task.NewHandler(store)    // igual: o Handler só conhece a interface Store
```

## pgx: o driver do Postgres

| Go (pgx)                                      | Node (`pg`)                                   | Quando usar                          |
| --------------------------------------------- | --------------------------------------------- | ------------------------------------ |
| `pgxpool.New(ctx, url)`                       | `new Pool({ connectionString })`              | uma vez, no `main.go`                |
| `pool.QueryRow(ctx, sql, args...).Scan(&...)` | `(await pool.query(sql, args)).rows[0]`       | uma linha (`SELECT ... WHERE id`, `INSERT ... RETURNING`) |
| `pool.Query(ctx, sql, args...)` + `rows.Next()` | `(await pool.query(sql, args)).rows`        | várias linhas (`SELECT` de lista)    |
| `pool.Exec(ctx, sql, args...)`                | `await pool.query(sql, args)`                 | comandos sem retorno (`DELETE`)      |
| `$1, $2...`                                   | `$1, $2...` (igual!)                          | sempre: nunca concatene valores no SQL |

**`Scan` recebe ponteiros.** `row.Scan(&task.ID, &task.Title, ...)` copia cada coluna
para um campo. É o mesmo motivo do `&body` no `DecodeJSON`: sem o `&`, o Scan receberia
uma cópia e não conseguiria preencher a sua variável.

**Erro do banco vira erro do domínio.** Quando nenhuma linha é encontrada, o pgx devolve
`pgx.ErrNoRows`. O store traduz isso para `ErrNotFound`, e o handler, que nunca ouviu
falar de SQL, responde 404:

```go
task, err := scanTask(row)
if errors.Is(err, pgx.ErrNoRows) {
	return Task{}, ErrNotFound
}
```

**Os outros erros ganham contexto com `%w`:** `fmt.Errorf("listar tarefas: %w", err)`.
No log, um erro aparece assim: `listar tarefas: failed to connect to ...`. O `%w`
preserva o erro original, então `errors.Is` continua funcionando.

## O que mudou no comportamento

- **O `ctx` agora é usado de verdade.** Todo método do `PostgresStore` repassa o `ctx`
  para a query. Se o cliente desconectar no meio de uma consulta, o pgx a cancela no banco.
- **O PostgresStore não tem mutex.** O acesso simultâneo é controlado pelo próprio Postgres,
  e o pool é seguro para várias goroutines ao mesmo tempo.
- **O ID e o `created_at` vêm do banco** (`GENERATED ALWAYS AS IDENTITY` e `DEFAULT now()`),
  devolvidos pelo `RETURNING` do `INSERT`.
- **O `/health` consulta o banco.** Se o Postgres cair, ele responde 503, o que é útil para
  orquestradores (Kubernetes, ECS) saberem que a instância não está saudável.
- **A API só sobe com o banco pronto.** O `main.go` dá 10 segundos para conectar e falha
  se não conseguir. No Docker Compose, o `depends_on` com `service_healthy` espera o
  `pg_isready` do Postgres responder antes de iniciar a API.

## Testes

| Arquivo                  | Tipo        | Usa              | Velocidade        |
| ------------------------ | ----------- | ---------------- | ----------------- |
| `handler_test.go`        | unitário    | `MemoryStore`    | milissegundos     |
| `postgres_store_test.go` | integração  | Postgres real    | décimos de segundo |

Os testes de integração usam o banco **`todo_test`**, separado do `todo`, e limpam a
tabela (`TRUNCATE`) antes de cada teste. Sem a variável `TEST_DATABASE_URL`, por exemplo
rodando `go test` fora do Docker, eles são **pulados** (`test.Skip`) em vez de falhar.

## `//go:embed`

O `schema.sql` é embutido no binário durante a compilação:

```go
//go:embed schema.sql
var schema string
```

O executável não depende do arquivo `.sql` em produção, e a imagem final continua tendo
só o binário. Projetos maiores usam uma ferramenta de migration (goose, golang-migrate)
para versionar cada alteração do banco; para uma tabela, o `CREATE TABLE IF NOT EXISTS` basta.
