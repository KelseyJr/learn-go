package task

import (
	"strings"
	"unicode/utf8"
)

const maxTitleLength = 200

// Title é um VALUE OBJECT: um valor sem identidade, definido só pelo conteúdo,
// que só pode existir se for válido.
//
// O campo é privado: de fora do pacote, a única forma de criar um Title é pelo
// NewTitle, que valida. Se fosse `type Title string`, qualquer pacote poderia
// escrever task.Title("") e burlar a validação.
//
// Repare que os métodos usam receiver por VALOR, e não ponteiro: um value object é
// imutável. Já a entidade Task usa ponteiro, porque os métodos dela a alteram.
type Title struct {
	value string
}

// NewTitle valida o texto e cria o Title. Espaços nas pontas são removidos.
func NewTitle(value string) (Title, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return Title{}, ErrTitleRequired
	}
	// Conta caracteres, não bytes: len("ção") é 5, mas são 3 caracteres
	if utf8.RuneCountInString(value) > maxTitleLength {
		return Title{}, ErrTitleTooLong
	}
	return Title{value: value}, nil
}

// String devolve o texto do título.
//
// Ter um método String() faz o Title satisfazer a interface fmt.Stringer, então
// fmt.Println(title) imprime o texto (≈ sobrescrever toString() no JS).
func (title Title) String() string {
	return title.value
}
