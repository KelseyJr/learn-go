package task

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Testes do domínio: puros, sem banco e sem HTTP. Rodam em milissegundos e não
// precisam do Docker: `go test ./internal/domain/...` funciona em qualquer lugar.

var (
	createdAt   = time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	completedAt = time.Date(2026, 1, 11, 18, 30, 0, 0, time.UTC)
)

func mustTitle(test *testing.T, value string) Title {
	test.Helper()
	title, err := NewTitle(value)
	if err != nil {
		test.Fatalf("NewTitle(%q): %v", value, err)
	}
	return title
}

func TestNewTitle(test *testing.T) {
	testCases := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{"válido", "Estudar Go", "Estudar Go", nil},
		{"remove espaços das pontas", "  Estudar Go  ", "Estudar Go", nil},
		{"vazio", "", "", ErrTitleRequired},
		{"só espaços", "   ", "", ErrTitleRequired},
		{"200 caracteres", strings.Repeat("a", 200), strings.Repeat("a", 200), nil},
		{"201 caracteres", strings.Repeat("a", 201), "", ErrTitleTooLong},
		{"200 caracteres acentuados (400 bytes)", strings.Repeat("ç", 200), strings.Repeat("ç", 200), nil},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			title, err := NewTitle(testCase.input)
			if !errors.Is(err, testCase.wantErr) {
				test.Fatalf("erro %v, esperado %v", err, testCase.wantErr)
			}
			if title.String() != testCase.want {
				test.Errorf("título %q, esperado %q", title.String(), testCase.want)
			}
		})
	}
}

func TestNewTaskStartsPending(test *testing.T) {
	task := New(mustTitle(test, "Estudar Go"), createdAt)

	if task.ID() != 0 || task.Done() || !task.CreatedAt().Equal(createdAt) {
		test.Fatalf("tarefa nova inesperada: id=%d done=%t createdAt=%v", task.ID(), task.Done(), task.CreatedAt())
	}
	if _, completed := task.CompletedAt(); completed {
		test.Error("tarefa nova não deveria ter data de conclusão")
	}
}

func TestCompleteRecordsWhen(test *testing.T) {
	task := New(mustTitle(test, "Estudar Go"), createdAt)
	task.Complete(completedAt)

	when, completed := task.CompletedAt()
	if !task.Done() || !completed || !when.Equal(completedAt) {
		test.Errorf("depois de Complete: done=%t completedAt=%v", task.Done(), when)
	}
}

func TestCompleteTwiceKeepsFirstDate(test *testing.T) {
	task := New(mustTitle(test, "Estudar Go"), createdAt)
	task.Complete(completedAt)
	task.Complete(completedAt.Add(24 * time.Hour))

	if when, _ := task.CompletedAt(); !when.Equal(completedAt) {
		test.Errorf("concluir de novo mudou a data para %v, esperado %v", when, completedAt)
	}
}

func TestReopenClearsCompletion(test *testing.T) {
	task := New(mustTitle(test, "Estudar Go"), createdAt)
	task.Complete(completedAt)
	task.Reopen()

	if _, completed := task.CompletedAt(); task.Done() || completed {
		test.Error("depois de Reopen, a tarefa deveria estar pendente e sem data de conclusão")
	}
}

func TestRenamePendingTask(test *testing.T) {
	task := New(mustTitle(test, "Estudar Go"), createdAt)

	if err := task.Rename(mustTitle(test, "Estudar Go a fundo")); err != nil {
		test.Fatalf("Rename: %v", err)
	}
	if task.Title().String() != "Estudar Go a fundo" {
		test.Errorf("título %q depois do Rename", task.Title())
	}
}

func TestCannotRenameCompletedTask(test *testing.T) {
	task := New(mustTitle(test, "Estudar Go"), createdAt)
	task.Complete(completedAt)

	err := task.Rename(mustTitle(test, "Outro título"))
	if !errors.Is(err, ErrCompletedTaskCannotBeRenamed) {
		test.Fatalf("erro %v, esperado ErrCompletedTaskCannotBeRenamed", err)
	}
	if task.Title().String() != "Estudar Go" {
		test.Errorf("o título mudou para %q mesmo com o erro", task.Title())
	}
}
