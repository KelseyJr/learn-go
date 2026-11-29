# TODO API com DDD e SOLID

A mesma API de tarefas (Postgres + GORM), organizada em **camadas DDD**
(arquitetura hexagonal, ou *ports and adapters*) e seguindo os princípios **SOLID**.
Para o DDD fazer sentido, o domínio ganhou regras de negócio de verdade:

- **uma tarefa concluída não pode ser renomeada** (a API responde 409 Conflict);
- **concluir registra a data** (`completed_at`), e reabrir apaga essa data;
- **concluir de novo** não muda a data original.

```bash
make todo-ddd        # sobe API + Postgres em http://localhost:8080 (Ctrl+C para parar)
make todo-ddd-test   # roda todos os testes (domínio, casos de uso, banco e HTTP)
make todo-ddd-psql   # abre o psql (com o banco rodando)
make todo-ddd-down   # desliga tudo (os dados continuam salvos no volume)
```

> Usa as mesmas portas do `todo-api-postgres` (8080 e 5432): rode um projeto de cada vez
> (`make todo-pg-down` antes de `make todo-ddd`).

```bash
curl -X POST localhost:8080/tasks -d '{"title": "Estudar DDD"}'
curl -X PATCH localhost:8080/tasks/1 -d '{"done": true}'        # completed_at é preenchido
curl -X PATCH localhost:8080/tasks/1 -d '{"title": "Outro"}'    # 409: tarefa concluída
curl -X PATCH localhost:8080/tasks/1 -d '{"done": false, "title": "Outro"}'  # reabre e renomeia
```

## As camadas

```
internal/
├── domain/task/            DOMÍNIO: as regras de negócio (não depende de nada)
│   ├── task.go             ←  entidade Task (campos privados + Rename, Complete, Reopen)
│   ├── title.go            ←  value object Title (só existe se for válido)
│   ├── errors.go           ←  erros do domínio
│   ├── repository.go       ←  interface Repository (a "porta" de saída)
│   └── task_test.go        ←  testes puros, sem banco
├── app/                    APLICAÇÃO: os casos de uso (orquestram o domínio)
│   ├── task_service.go     ←  CreateTask, UpdateTask, ... 
│   └── task_service_test.go ← testes com um repositório falso, sem banco
├── postgres/               ADAPTADOR DE SAÍDA: implementa o Repository com GORM
│   ├── database.go         ←  Connect, Ping, Close, Migrate
│   ├── task_repository.go  ←  taskRecord (formato da tabela) + conversões
│   └── task_repository_test.go
└── api/                    ADAPTADOR DE ENTRADA: HTTP → casos de uso → JSON
    ├── router.go           ←  rotas + /health
    ├── task_handler.go     ←  handlers (sem regra de negócio)
    ├── dto.go              ←  formato do JSON de entrada e saída
    ├── errors.go           ←  erro do domínio → status HTTP
    ├── json.go, middleware.go
    └── task_handler_test.go ← testes de ponta a ponta, com o banco

cmd/api/main.go             COMPOSITION ROOT: o único lugar que liga as camadas
```

As dependências apontam **sempre para dentro**, em direção ao domínio:

```
   api (HTTP) ──▶ app (casos de uso) ──▶ domain/task (regras) ◀── postgres (banco)
```

Isso foi conferido com `go list`, que mostra o que cada pacote importa:

| Camada         | Importa                                           | Não conhece      |
| -------------- | ------------------------------------------------- | ---------------- |
| `domain/task`  | só a biblioteca padrão (`context`, `time`, ...)   | GORM, HTTP, app  |
| `app`          | `domain/task`                                     | GORM, HTTP       |
| `postgres`     | `domain/task` + GORM                              | app, api         |
| `api`          | `app` + `domain/task` + `net/http`                | GORM, postgres   |

## Os conceitos de DDD, e onde estão

| Conceito                    | O que é                                                    | Onde                          |
| --------------------------- | ---------------------------------------------------------- | ----------------------------- |
| **Entidade**                | tem identidade (ID) e regras; campos privados              | `domain/task/task.go`         |
| **Value Object**            | valor sem identidade, imutável, sempre válido              | `domain/task/title.go`        |
| **Repository (porta)**      | contrato de persistência, declarado pelo domínio           | `domain/task/repository.go`   |
| **Application Service**     | casos de uso: orquestra o domínio, sem regras próprias     | `app/task_service.go`         |
| **Adaptador de saída**      | implementa a porta com uma tecnologia (Postgres + GORM)    | `postgres/`                   |
| **Adaptador de entrada**    | recebe o mundo externo (HTTP) e chama os casos de uso      | `api/`                        |
| **Modelo de persistência**  | o formato da tabela, separado da entidade                  | `taskRecord` em `postgres/`   |
| **DTO**                     | o formato do JSON, separado da entidade                    | `api/dto.go`                  |

## SOLID neste projeto

| Princípio | Onde aparece |
| --------- | ------------ |
| **S**: responsabilidade única | cada camada tem um motivo para mudar: regra nova → `domain`; nova rota → `api`; troca de banco → `postgres` |
| **O**: aberto/fechado | uma nova forma de entrada (CLI, fila) seria um novo adaptador chamando os mesmos casos de uso, sem alterar nada que já existe |
| **L**: Liskov | o `TaskRepository` (Postgres) e o `fakeRepository` (testes) são intercambiáveis: os casos de uso funcionam igual com os dois |
| **I**: segregação de interfaces | a API declara a interface `TaskService` só com os métodos que usa; o `/health` recebe uma única função |
| **D**: inversão de dependência | o `app` depende de `task.Repository` (interface), e não do Postgres; o `main.go` injeta a implementação |

## O caminho de uma requisição

```
PATCH /tasks/1  {"title": "Outro"}
  │
  ▼
api.TaskHandler.update ──── lê o JSON (DTO) e o {id}
  │
  ▼
app.TaskService.UpdateTask ── busca a tarefa, cria o Title, chama Rename
  │
  ▼
task.Task.Rename ─────────── REGRA: tarefa concluída → ErrCompletedTaskCannotBeRenamed
  │
  ▼ (o erro volta subindo)
api.respondError ─────────── ErrCompletedTaskCannotBeRenamed → 409 Conflict
```

Se a regra passasse, o caminho continuaria no `postgres.TaskRepository.Update`, que
converte a entidade para `taskRecord` e grava com o GORM.

## Detalhes de Go que aparecem aqui

- **Campos privados protegem a entidade.** De fora do pacote `task`, não dá para escrever
  `t.done = true`: só pelos métodos. É o `private` do TS, só que no nível de pacote.
- **Value object com struct, não com `type Title string`.** Com `type Title string`, qualquer
  pacote poderia fazer `task.Title("")` e burlar a validação.
- **Receiver por valor no value object, por ponteiro na entidade.** O `Title` é imutável; a
  `Task` muda quando os métodos são chamados.
- **Getters sem "Get".** `task.Title()`, e não `task.GetTitle()`: é a convenção do Go.
- **`task.Restore`** reconstrói uma entidade a partir do banco. Como os campos são privados,
  o pacote `postgres` não conseguiria montar uma `Task` de outra forma.
- **Cuidado com o nome do pacote.** Fora do domínio, nenhuma variável se chama `task`
  (`existing`, `found`, `created`...): esse nome esconderia o pacote `task`, e
  `task.NewTitle` deixaria de funcionar naquela função.
- **`var _ task.Repository = (*TaskRepository)(nil)`** faz o compilador conferir que o
  repositório satisfaz a interface do domínio.
- **Relógio injetado.** O `TaskService` recebe uma função `clock` em vez de chamar
  `time.Now()` direto. Nos testes, o "agora" é fixo, e as datas podem ser comparadas.

## Testes: a pirâmide

| Pacote         | Tipo               | Precisa de banco? | Testes |
| -------------- | ------------------ | ----------------- | ------ |
| `domain/task`  | unitário (regras)  | não               | 7      |
| `app`          | unitário (casos de uso, com repositório falso) | não | 6 |
| `postgres`     | integração         | sim               | 4      |
| `api`          | ponta a ponta      | sim               | 6      |

Os testes de domínio e de casos de uso rodam **sem Docker**, em milissegundos: é o ganho
prático de as regras não dependerem do banco. Os de `postgres` e `api` usam o banco
`todo_test` e rodam com `-p 1` (um pacote por vez), porque os dois limpam a mesma tabela.

## O custo

Comparado ao `todo-api-postgres`, este projeto tem **o dobro de arquivos** para fazer a mesma
coisa, mais as duas regras novas. A entidade é convertida em `taskRecord` para salvar e em
`taskResponse` para responder. Num CRUD simples, isso costuma ser exagero.

O DDD compensa quando o domínio tem **muitas regras** que mudam com frequência e precisam
ser testadas isoladas, e quando **vários times** mexem no mesmo sistema. Para aprender, vale
comparar os dois projetos lado a lado: o `handler.go` daqui não tem nenhuma regra, enquanto
o do `todo-api-postgres` valida o título por conta própria.
