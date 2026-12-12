package api

import (
	"errors"
	"regexp"
	"strings"

	"github.com/privadosIA/translater/character"
)

// inputFile es el «archivo» que se nombra en los errores de un JSON recibido
// por la API: no hay un archivo real todavía.
const inputFile = "entrada"

// fieldPrefix reconoce un mensaje de decodificación que empieza por la ruta del
// campo, como «meta.preserve_case: se esperaba bool».
var fieldPrefix = regexp.MustCompile(`^([A-Za-z_][\w.\[\]"-]*): (.+)$`)

// problemsOf aplana el error de [character.Parse] en una lista de problemas con
// archivo, ruta de campo y mensaje, en el mismo orden que la validación. Los
// errores de decodificación (JSON mal formado, campo desconocido) no son
// [*character.FieldError] y salen con la ruta cuando el mensaje la trae.
func problemsOf(err error) []Problem {
	var out []Problem
	var walk func(error)
	walk = func(e error) {
		if multi, ok := e.(interface{ Unwrap() []error }); ok {
			for _, inner := range multi.Unwrap() {
				walk(inner)
			}
			return
		}
		var fe *character.FieldError
		if errors.As(e, &fe) {
			out = append(out, Problem{File: fe.File, Path: fe.Path, Message: fe.Msg})
			return
		}
		msg := strings.TrimPrefix(e.Error(), inputFile+": ")
		p := Problem{File: inputFile, Message: msg}
		if m := fieldPrefix.FindStringSubmatch(msg); m != nil {
			p.Path, p.Message = m[1], m[2]
		}
		out = append(out, p)
	}
	walk(err)
	return out
}
