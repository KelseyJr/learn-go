// Package task é o DOMÍNIO das tarefas: as regras de negócio, sem nenhuma
// dependência de infraestrutura. Repare nos imports deste pacote: nada de GORM,
// SQL ou HTTP. Por isso ele pode ser testado sem banco e sem servidor.
package task

import "time"

// Task é uma ENTIDADE: tem identidade (o ID) e comportamento (as regras).
//
// Os campos são privados (letra minúscula): de fora do pacote, ninguém altera uma
// tarefa diretamente. Toda mudança passa pelos métodos Rename, Complete e Reopen,
// que garantem as regras de negócio. No TS seria uma class com campos `private`.
//
// O receiver dos métodos se chama `task`, igual ao pacote. Aqui dentro não há
// conflito, porque um pacote nunca se refere a si mesmo pelo nome.
type Task struct {
	id          int64
	title       Title
	done        bool
	createdAt   time.Time
	completedAt time.Time // zero value (time.Time{}) = ainda não foi concluída
}

// New cria uma tarefa nova, ainda não salva: o ID é definido pelo repositório ao salvar.
func New(title Title, now time.Time) *Task {
	return &Task{title: title, createdAt: now}
}

// Restore reconstrói uma tarefa que já existe, a partir dos dados salvos.
//
// É usada pela persistência (internal/postgres) ao ler do banco. Não aplica as
// regras de criação, porque os dados já foram validados quando a tarefa foi criada.
func Restore(id int64, title string, done bool, createdAt, completedAt time.Time) *Task {
	return &Task{
		id:          id,
		title:       Title{value: title},
		done:        done,
		createdAt:   createdAt,
		completedAt: completedAt,
	}
}

// Os getters abaixo seguem a convenção do Go de NÃO usar o prefixo "Get":
// task.Title(), e não task.GetTitle().

// ID devolve o identificador da tarefa (0 enquanto ela não foi salva).
func (task *Task) ID() int64 { return task.id }

// Title devolve o título da tarefa.
func (task *Task) Title() Title { return task.title }

// Done informa se a tarefa está concluída.
func (task *Task) Done() bool { return task.done }

// CreatedAt devolve quando a tarefa foi criada.
func (task *Task) CreatedAt() time.Time { return task.createdAt }

// CompletedAt devolve quando a tarefa foi concluída. O segundo retorno é false se
// ela ainda não foi concluída (o idioma "comma ok", o mesmo da leitura de um map).
func (task *Task) CompletedAt() (time.Time, bool) {
	return task.completedAt, !task.completedAt.IsZero()
}

// Rename troca o título da tarefa.
//
// Regra de negócio: uma tarefa concluída não pode ser renomeada.
func (task *Task) Rename(title Title) error {
	if task.done {
		return ErrCompletedTaskCannotBeRenamed
	}
	task.title = title
	return nil
}

// Complete marca a tarefa como concluída e registra quando.
//
// Regra de negócio: concluir uma tarefa já concluída não muda nada (mantém a data original).
func (task *Task) Complete(now time.Time) {
	if task.done {
		return
	}
	task.done = true
	task.completedAt = now
}

// Reopen volta a tarefa para pendente e apaga a data de conclusão.
func (task *Task) Reopen() {
	task.done = false
	task.completedAt = time.Time{}
}
