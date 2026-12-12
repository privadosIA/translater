package character

import (
	"errors"
	"fmt"
	"strings"
)

// Part es un trozo de una [Template]: un texto literal o una referencia a una
// categoría de wildcards. Exactamente uno de los dos campos está relleno.
type Part struct {
	Literal  string // texto tal cual, con {{ y }} ya convertidos en { y }
	Category string // nombre de la categoría de {categoria}
}

// Template es un texto con comodines ya analizado. La comparten la validación
// y el motor, de modo que lo que se acepta al cargar es lo que se sabe expandir.
type Template []Part

// ParseTemplate analiza un texto de direct_map, regex_rules.replace o
// injectors. {categoria} es un comodín y {{ y }} son llaves literales.
//
// Si regexReplace es true, text es el reemplazo de una regla regex y las
// secuencias de [regexp.Regexp.Expand] se dejan tal cual en los literales: `$$`
// es un dólar literal y `${nombre}` una referencia a un grupo de captura, no
// un comodín.
func ParseTemplate(text string, regexReplace bool) (Template, error) {
	var (
		parts Template
		lit   strings.Builder
	)
	flush := func() {
		if lit.Len() > 0 {
			parts = append(parts, Part{Literal: lit.String()})
			lit.Reset()
		}
	}

	for i := 0; i < len(text); {
		next := byte(0)
		if i+1 < len(text) {
			next = text[i+1]
		}
		switch c := text[i]; {
		case regexReplace && c == '$' && next == '$':
			lit.WriteString("$$")
			i += 2
		case regexReplace && c == '$' && next == '{':
			end := strings.IndexByte(text[i+2:], '}')
			if end < 0 {
				return nil, errors.New("${ sin cerrar en el reemplazo")
			}
			lit.WriteString(text[i : i+end+3])
			i += end + 3
		case c == '{' && next == '{':
			lit.WriteByte('{')
			i += 2
		case c == '}' && next == '}':
			lit.WriteByte('}')
			i += 2
		case c == '{':
			end := strings.IndexByte(text[i+1:], '}')
			if end < 0 {
				return nil, errors.New("llave { sin cerrar (escribe {{ para una llave literal)")
			}
			name := text[i+1 : i+1+end]
			if !categoryPattern.MatchString(name) {
				return nil, fmt.Errorf("%q no es un nombre de categoría válido (escribe {{ para una llave literal)", "{"+name+"}")
			}
			flush()
			parts = append(parts, Part{Category: name})
			i += end + 2
		case c == '}':
			return nil, errors.New("llave } sin pareja (escribe }} para una llave literal)")
		default:
			lit.WriteByte(c)
			i++
		}
	}
	flush()
	return parts, nil
}

// Categories devuelve, en orden de aparición, las categorías que referencia.
func (t Template) Categories() []string {
	var cats []string
	for _, p := range t {
		if p.Category != "" {
			cats = append(cats, p.Category)
		}
	}
	return cats
}
