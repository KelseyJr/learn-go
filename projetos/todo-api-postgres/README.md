# TODO API com Postgres (GORM)

A mesma API do [`todo-api`](../todo-api), agora salvando as tarefas no **Postgres**
usando o **GORM**, o ORM mais usado em Go. O objetivo é ver na prática o ganho da
interface `Store`: **o código do `handler.go` não mudou** (só um comentário). Entrou
um `GormStore` com os métodos da interface, e o `main.go` passou a usá-lo.

> A primeira versão deste projeto usava SQL escrito à mão com o driver pgx.
> Ela continua no histórico do Git (commit `f54edc2`), útil para comparar.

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
├── go.mod / go.sum              ← + GORM e o driver de Postgres dele
├── compose.yml                  ← NOVO: API + Postgres + serviço de testes
├── docker/postgres-init.sql     ← NOVO: cria o banco de testes (todo_test)
├── cmd/api/main.go              ← conecta no banco e usa o GormStore
└── internal/
    ├── database/database.go     ← NOVO: Connect, Ping, Close e Migrate (AutoMigrate)
    ├── httpx/                   ← igual
    └── task/
        ├── model.go             ← + tags gorm:"..." na struct Task
        ├── handler.go           ← código igual (só um comentário mudou)
        ├── handler_test.go      ← mesmos testes, agora contra o banco de teste
        ├── gorm_store.go        ← NOVO: o mesmo CRUD, com GORM (substitui o store.go)
        └── gorm_store_test.go   ← NOVO: testes do store contra o banco
```

A troca de armazenamento no `main.go`:

```go
store := task.NewMemoryStore()  // todo-api
store := task.NewGormStore(db)  // aqui
handler := task.NewHandler(store) // igual: o Handler só conhece a interface Store
```

O store em memória (`MemoryStore`) não existe neste projeto: aqui só há um store, o
`GormStore`, usado tanto pela API quanto pelos testes.

## Organização do `main.go`

O `run()` é um "índice": cada etapa da inicialização é uma função própria.

```go
func run() error {
	config := loadConfig()                                       // variáveis de ambiente

	db, err := setupDatabase(config.databaseURL, config.logSQL)  // conecta + AutoMigrate
	if err != nil {
		return err
	}
	defer database.Close(db)                                     // fecha DEPOIS que o servidor parar

	router := newRouter(db)                                      // store → handler → rotas
	return serve(config.address, router)                         // servidor + graceful shutdown
}
```

Duas regras seguidas aqui:

- **Quem recebe o recurso é quem fecha.** `setupDatabase` devolve a conexão aberta e o
  `defer Close` fica no `run()`. Dentro de `setupDatabase`, o `defer` fecharia a conexão
  assim que a função retornasse.
- **As funções devolvem `error`, e só o `main` encerra o processo.** `os.Exit` e
  `log.Fatal` encerram o programa sem executar os `defer`s.

Para comparar: a função especial `init()` do Go, que roda sozinha antes do `main`,
**não** é um bom lugar para conectar ao banco. Ela não pode devolver erro, roda em todo
import (inclusive nos testes) e obriga a guardar a conexão numa variável global.

## O model: uma struct, duas bibliotecas

```go
type Task struct {
	ID        int64     `json:"id" gorm:"primaryKey"`
	Title     string    `json:"title" gorm:"not null"`
	Done      bool      `json:"done" gorm:"not null;default:false"`
	CreatedAt time.Time `json:"created_at" gorm:"not null"`
}
```

A tag `json` é lida pelo `encoding/json`, e a tag `gorm` pelo GORM. Pelas **convenções**
do GORM, sem nenhuma configuração extra: struct `Task` → tabela `tasks`; campo `ID` →
chave primária com auto incremento; `CreatedAt` → coluna `created_at`, preenchida
automaticamente ao criar.

## GORM ↔ Drizzle ↔ SQL

| GORM                                              | Drizzle                                        | SQL gerado                                   |
| ------------------------------------------------- | ---------------------------------------------- | -------------------------------------------- |
| `db.Order("id").Find(&tasks)`                     | `db.select().from(tasks).orderBy(tasks.id)`    | `SELECT * FROM tasks ORDER BY id`            |
| `db.First(&task, id)`                             | `db.query.tasks.findFirst({ where: ... })`     | `SELECT * ... WHERE id = $1 ORDER BY id LIMIT 1` |
| `db.Where("done = ?", false).Find(&tasks)`        | `db.select().from(tasks).where(eq(tasks.done, false))` | `SELECT * ... WHERE done = $1`       |
| `db.Create(&task)`                                | `db.insert(tasks).values(...).returning()`     | `INSERT ... RETURNING id`                    |
| `db.Model(&task).Select("title", "done").Updates(task)` | `db.update(tasks).set({...}).where(...)` | `UPDATE tasks SET title = $1, done = $2 WHERE id = $3` |
| `db.Delete(&Task{}, id)`                          | `db.delete(tasks).where(eq(tasks.id, id))`     | `DELETE FROM tasks WHERE id = $1`            |
| `db.AutoMigrate(&Task{})`                         | `drizzle-kit push`                             | `CREATE TABLE` / `ALTER TABLE`               |

Três padrões aparecem em toda chamada:

- **`WithContext(ctx)`** repassa o context: se o cliente desconectar, a query é cancelada.
- **Ponteiros** (`&tasks`, `&task`): o GORM preenche a **sua** variável com o resultado,
  como o `Scan` e o `DecodeJSON`.
- **`.Error`** no final: o GORM devolve o erro como campo, e não como segundo retorno.

## Pegadinhas do GORM (todas aparecem no código)

**1. `Updates` com struct ignora zero values.** `done: false`, `title: ""` e `0` são
pulados sem aviso. Sem o `Select("title", "done")` no `Update`, desmarcar uma tarefa
simplesmente não seria salvo. O teste `TestGormStoreUpdateSavesZeroValues` existe por
isso: ele falha se alguém remover o `Select`.

**2. O `AutoMigrate` altera o banco existente.** Ao subir esta versão sobre a tabela
criada pela versão pgx, ele executou sozinho:

```sql
ALTER TABLE "tasks" ALTER COLUMN "created_at" DROP DEFAULT
```

A struct não declara um default para `created_at`, então o GORM ajustou o banco para
ficar igual a ela. O AutoMigrate cria e altera, mas **nunca apaga nem renomeia** colunas.
Por mudanças silenciosas assim, muitos times usam migrations versionadas (goose,
golang-migrate) em produção.

**3. `First` vs `Take`.** `First` adiciona `ORDER BY id`; `Take` pega qualquer linha.
Os dois devolvem `gorm.ErrRecordNotFound` quando não acham nada, e o store traduz
isso para `ErrNotFound`, que o handler transforma em 404.

**4. Soft delete.** Se a struct tiver um campo `DeletedAt gorm.DeletedAt`, ou embutir
`gorm.Model`, o `Delete` passa a só marcar a data de exclusão, e todas as consultas
começam a filtrar essas linhas automaticamente. Este projeto não usa isso.

## Segurança: SQL injection no GORM

O GORM envia os valores sempre como parâmetros (`$1`, `$2`...). Testado na prática:
um `POST` com o título `x' OR '1'='1` foi salvo como texto comum.

```go
db.Where("title = ?", title)          // ✅ seguro: o ? vira parâmetro
db.First(&task, id)                   // ✅ seguro: id é int64
db.Where("title = '" + title + "'")   // ❌ concatenação: vulnerável
db.Order(request.URL.Query().Get("sort")) // ❌ nome de coluna vindo do usuário
db.First(&task, idQueVeioComoString)  // ❌ a documentação do GORM avisa: use "id = ?"
```

## Ver o SQL gerado

O `compose.yml` liga `LOG_SQL=true`, então cada SQL aparece no log da API:

```
sql="UPDATE "tasks" SET "title"=$1$,"done"=$2$ WHERE "id" = $3$"
```

O log mostra os parâmetros (o GORM exibe `$1` como `$1$`) e não os valores, que é como a
query é enviada de verdade. Isso também evita gravar dados de usuários no log.

## Testes

| Arquivo              | O que testa                                  | Usa            |
| -------------------- | -------------------------------------------- | -------------- |
| `handler_test.go`    | as rotas HTTP (status, JSON, validações)     | Postgres real  |
| `gorm_store_test.go` | o store direto (CRUD, zero values, 404)      | Postgres real  |

Todos os testes são de **integração**: usam o banco **`todo_test`**, separado do `todo`,
e limpam a tabela (`TRUNCATE`) antes de cada teste. Sem a variável `TEST_DATABASE_URL`,
por exemplo rodando `go test` fora do Docker, eles são **pulados** (`test.Skip`) em vez
de falhar. Rode sempre com `make todo-pg-test`.

## Outros comportamentos

- **O GormStore não tem mutex.** O acesso simultâneo é controlado pelo Postgres, e o
  `*gorm.DB` mantém um pool de conexões seguro para várias goroutines.
- **O `/health` consulta o banco.** Se o Postgres cair, ele responde 503, o que é útil
  para orquestradores (Kubernetes, ECS) saberem que a instância não está saudável.
- **A API só sobe com o banco pronto.** O `main.go` dá 10 segundos para conectar, e o
  `depends_on` com `service_healthy` do Compose espera o Postgres responder antes de
  iniciar a API.
