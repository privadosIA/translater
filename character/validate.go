package character

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

var (
	// idPattern es el formato de meta.id: minúsculas, dígitos y guiones.
	idPattern = regexp.MustCompile(`^[a-z0-9-]+$`)
	// categoryPattern es el formato de un nombre de categoría de wildcards.
	categoryPattern = regexp.MustCompile(`^[a-z0-9_-]+$`)
)

// FieldError es un problema de validación localizado en un campo de un archivo.
type FieldError struct {
	File string // archivo del paquete
	Path string // ruta del campo, p. ej. regex_rules[2].pattern
	Msg  string
}

func (e *FieldError) Error() string {
	return fmt.Sprintf("%s: %s: %s", e.File, e.Path, e.Msg)
}

// Parse decodifica y valida el paquete de personaje contenido en data.
// file solo se usa para nombrar el origen en los mensajes de error.
//
// Si el paquete tiene varios problemas, el error devuelto los agrupa todos
// (véase [errors.Join]) y cada uno es un [*FieldError] con su ruta.
func Parse(file string, data []byte) (*Character, error) {
	c, err := decode(file, data)
	if err != nil {
		return nil, err
	}
	if err := validate(file, c); err != nil {
		return nil, err
	}
	return c, nil
}

// validate comprueba un paquete ya decodificado y compila sus expresiones
// regulares. Recoge todos los problemas en lugar de parar en el primero.
func validate(file string, c *Character) error {
	v := &validator{file: file, wildcards: c.Wildcards}
	v.meta(c.Meta)
	v.wildcardBlock(c.Wildcards)
	v.directMap(c.DirectMap)
	v.regexRules(c.RegexRules)
	v.injectors(c.Injectors)
	return errors.Join(v.errs...)
}

type validator struct {
	file      string
	wildcards Wildcards
	errs      []error
}

func (v *validator) add(path, format string, args ...any) {
	v.errs = append(v.errs, &FieldError{File: v.file, Path: path, Msg: fmt.Sprintf(format, args...)})
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func (v *validator) meta(m Meta) {
	if !idPattern.MatchString(m.ID) {
		v.add("meta.id", "no cumple el formato (solo minúsculas, dígitos y guiones): %q", m.ID)
	}
	if blank(m.Name) {
		v.add("meta.name", "no puede estar vacío")
	}
	if blank(m.Description) {
		v.add("meta.description", "no puede estar vacío")
	}
	if m.DefaultIntensity < 1 || m.DefaultIntensity > 5 {
		v.add("meta.default_intensity", "la intensidad debe estar entre 1 y 5 (hay %d)", m.DefaultIntensity)
	}
	for i, src := range m.Sources {
		if blank(src) {
			v.add(fmt.Sprintf("meta.sources[%d]", i), "no puede estar vacío")
		}
	}
}

func (v *validator) wildcardBlock(w Wildcards) {
	for _, name := range slices.Sorted(maps.Keys(w)) {
		path := "wildcards." + name
		if !categoryPattern.MatchString(name) {
			v.add(path, "el nombre de categoría solo admite minúsculas, dígitos, guiones y guiones bajos")
		}
		if len(w[name]) == 0 {
			v.add(path, "debe tener al menos un texto")
		}
	}
}

func (v *validator) directMap(m DirectMap) {
	seen := make(map[string]string) // clave en minúsculas -> primera clave que la usó
	for _, key := range slices.Sorted(maps.Keys(m)) {
		path := fmt.Sprintf("direct_map[%q]", key)
		if blank(key) {
			v.add(path, "la clave no puede estar vacía")
		}
		folded := strings.ToLower(key)
		if first, dup := seen[folded]; dup {
			v.add(path, "clave duplicada sin distinguir mayúsculas: %q y %q", first, key)
		} else {
			seen[folded] = key
		}
		if len(m[key]) == 0 {
			v.add(path, "debe tener al menos una alternativa")
		}
		for i, alt := range m[key] {
			v.refs(fmt.Sprintf("%s[%d]", path, i), alt, false)
		}
	}
}

func (v *validator) regexRules(rules []RegexRule) {
	names := make(map[string]int) // nombre -> índice de la primera regla que lo usa
	for i := range rules {
		r := &rules[i]
		path := fmt.Sprintf("regex_rules[%d]", i)

		switch first, dup := names[r.Name]; {
		case blank(r.Name):
			v.add(path+".name", "no puede estar vacío")
		case dup:
			v.add(path+".name", "nombre duplicado %q (ya lo usa regex_rules[%d])", r.Name, first)
		default:
			names[r.Name] = i
		}

		if r.Pattern == "" {
			v.add(path+".pattern", "no puede estar vacío")
		} else if re, err := regexp.Compile(r.Pattern); err != nil {
			v.add(path+".pattern", "regla %q: patrón inválido: %v", r.Name, err)
		} else {
			r.Regexp = re
		}

		if !r.replaceSet {
			v.add(path+".replace", "falta el campo obligatorio (usa \"\" para borrar lo encontrado)")
		}
		v.refs(path+".replace", r.Replace, true)

		switch r.Scope {
		case ScopeWord, ScopeSentence, ScopeText:
		default:
			v.add(path+".scope", "ámbito %q no válido (usa %s, %s o %s)", r.Scope, ScopeWord, ScopeSentence, ScopeText)
		}
		if r.Probability < 0 || r.Probability > 1 {
			v.add(path+".probability", "debe estar entre 0 y 1 (hay %v)", r.Probability)
		}
		if r.MinIntensity < 1 || r.MinIntensity > 5 {
			v.add(path+".min_intensity", "debe estar entre 1 y 5 (hay %d)", r.MinIntensity)
		}
	}
}

func (v *validator) injectors(in Injectors) {
	for _, list := range []struct {
		name  string
		items []string
	}{{"prefix", in.Prefix}, {"middle", in.Middle}, {"suffix", in.Suffix}} {
		for i, text := range list.items {
			path := fmt.Sprintf("injectors.%s[%d]", list.name, i)
			if blank(text) {
				v.add(path, "no puede estar vacío")
				continue
			}
			v.refs(path, text, false)
		}
	}
}

// refs comprueba que cada {categoria} de text existe en wildcards.
func (v *validator) refs(path, text string, regexReplace bool) {
	cats, err := wildcardRefs(text, regexReplace)
	if err != nil {
		v.add(path, "%v", err)
		return
	}
	for _, cat := range cats {
		if _, ok := v.wildcards[cat]; !ok {
			v.add(path, "la categoría %q no existe en wildcards", cat)
		}
	}
}

// wildcardRefs devuelve, en orden de aparición, las categorías referenciadas
// en text con la sintaxis {categoria}. Las llaves literales se escriben {{ y }}.
//
// Si regexReplace es true, text es el reemplazo de una regla regex y las
// secuencias de [regexp.Regexp.Expand] no cuentan como comodines: `$$` es un
// dólar literal y `${nombre}` es una referencia a un grupo de captura.
func wildcardRefs(text string, regexReplace bool) ([]string, error) {
	var cats []string
	for i := 0; i < len(text); {
		next := byte(0)
		if i+1 < len(text) {
			next = text[i+1]
		}
		switch c := text[i]; {
		case regexReplace && c == '$' && next == '$':
			i += 2
		case regexReplace && c == '$' && next == '{':
			end := strings.IndexByte(text[i+2:], '}')
			if end < 0 {
				return nil, errors.New("${ sin cerrar en el reemplazo")
			}
			i += end + 3
		case c == '{' && next == '{', c == '}' && next == '}':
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
			cats = append(cats, name)
			i += end + 2
		case c == '}':
			return nil, errors.New("llave } sin pareja (escribe }} para una llave literal)")
		default:
			i++
		}
	}
	return cats, nil
}
