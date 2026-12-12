package translate

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/privadosIA/translater/character"
)

// lexEntry es una clave de direct_map ya preparada para buscarla en un texto.
type lexEntry struct {
	key   string
	words []string // palabras de la clave, en minúsculas
	seps  []string // separadores entre palabras (len(words)-1); " " vale por espacios y tabuladores
	alts  []character.Template
}

// lexIndex indexa las claves de direct_map por su primera palabra, con las más
// largas primero, para que una expresión gane a las claves que la contienen.
type lexIndex struct {
	byFirst map[string][]*lexEntry
}

func buildLexIndex(c *character.Character, tpl *templates) (*lexIndex, error) {
	idx := &lexIndex{byFirst: make(map[string][]*lexEntry)}

	keys := make([]string, 0, len(c.DirectMap))
	for k := range c.DirectMap {
		keys = append(keys, k)
	}
	sort.Strings(keys) // el recorrido de un mapa es aleatorio; el índice no puede serlo

	for _, key := range keys {
		e, err := newLexEntry(key)
		if err != nil {
			return nil, err
		}
		for _, alt := range c.DirectMap[key] {
			t, err := tpl.parse(alt, false)
			if err != nil {
				return nil, fmt.Errorf("direct_map[%q]: %w", key, err)
			}
			e.alts = append(e.alts, t)
		}
		if len(e.alts) == 0 {
			return nil, fmt.Errorf("direct_map[%q]: no tiene alternativas", key)
		}
		idx.byFirst[e.words[0]] = append(idx.byFirst[e.words[0]], e)
	}
	for _, list := range idx.byFirst {
		sort.SliceStable(list, func(i, j int) bool {
			if len(list[i].words) != len(list[j].words) {
				return len(list[i].words) > len(list[j].words)
			}
			return len(list[i].key) > len(list[j].key)
		})
	}
	return idx, nil
}

func newLexEntry(key string) (*lexEntry, error) {
	ws := wordBounds(key)
	if len(ws) == 0 || ws[0].start != 0 || ws[len(ws)-1].end != len(key) {
		return nil, fmt.Errorf("direct_map[%q]: la clave debe empezar y acabar en una palabra", key)
	}
	e := &lexEntry{key: key}
	for i, w := range ws {
		e.words = append(e.words, strings.ToLower(key[w.start:w.end]))
		if i+1 < len(ws) {
			sep := key[w.end:ws[i+1].start]
			if strings.TrimLeft(sep, " \t") == "" {
				sep = " "
			}
			e.seps = append(e.seps, sep)
		}
	}
	return e, nil
}

// sepMatches indica si el separador del texto cumple el de la clave: " " vale
// por cualquier racha de espacios y tabuladores; otro separador debe coincidir.
func sepMatches(src, want string) bool {
	if want == " " {
		return src != "" && strings.TrimLeft(src, " \t") == ""
	}
	return src == want
}

// match devuelve cuántas palabras de ws, desde i, cubre la entrada, o 0 si no coincide.
func (e *lexEntry) match(s string, ws []bounds, lower []string, i int) int {
	n := len(e.words)
	if i+n > len(ws) {
		return 0
	}
	for k := 0; k < n; k++ {
		if lower[i+k] != e.words[k] {
			return 0
		}
		if k+1 < n && !sepMatches(s[ws[i+k].end:ws[i+k+1].start], e.seps[k]) {
			return 0
		}
	}
	return n
}

// lexical sustituye por sus alternativas las palabras y expresiones de s que
// coinciden con una clave de direct_map. Lo sustituido queda tras un marcador
// para que las reglas posteriores no lo reprocesen.
func (r *run) lexical(s string) (string, error) {
	idx := r.t.lex
	if len(idx.byFirst) == 0 {
		return s, nil
	}
	ws := wordBounds(s)
	lower := make([]string, len(ws))
	for i, w := range ws {
		lower[i] = strings.ToLower(s[w.start:w.end])
	}

	var b strings.Builder
	last := 0
	for i := 0; i < len(ws); {
		n := 0
		var hit *lexEntry
		for _, e := range idx.byFirst[lower[i]] {
			if n = e.match(s, ws, lower, i); n > 0 {
				hit = e
				break
			}
		}
		if hit == nil {
			i++
			continue
		}

		start, end := ws[i].start, ws[i+n-1].end
		repl := r.pickAlternative(hit)
		if r.t.char.Meta.KeepCase() {
			repl = adaptCase(s[start:end], repl)
		}
		mk, err := r.newMarker(repl)
		if err != nil {
			return "", err
		}
		r.spans[mk-markerFirst].lexical = true
		b.WriteString(s[last:start])
		b.WriteRune(mk)
		last = end
		i += n
	}
	b.WriteString(s[last:])
	return b.String(), nil
}

// pickAlternative elige la alternativa de una entrada y expande sus comodines.
func (r *run) pickAlternative(e *lexEntry) string {
	alt := e.alts[0]
	if len(e.alts) > 1 {
		alt = e.alts[r.rng.IntN(len(e.alts))]
	}
	return r.t.tpl.expand(alt, r.rng, false)
}

// adaptCase copia a repl el patrón de mayúsculas de src: todo en mayúsculas si
// src lo está (con al menos dos letras), inicial en mayúscula si src la tiene,
// y repl tal cual en cualquier otro caso.
func adaptCase(src, repl string) string {
	letters, upper := 0, 0
	firstUpper := false
	for _, c := range src {
		if !unicode.IsLetter(c) {
			continue
		}
		if letters == 0 {
			firstUpper = unicode.IsUpper(c)
		}
		letters++
		if unicode.IsUpper(c) {
			upper++
		}
	}
	switch {
	case letters >= 2 && upper == letters:
		return strings.ToUpper(repl)
	case firstUpper:
		return upperFirstRune(repl)
	default:
		return repl
	}
}

// upperFirstRune pasa a mayúscula la primera letra de s.
func upperFirstRune(s string) string {
	for i, c := range s {
		if unicode.IsLetter(c) {
			return s[:i] + string(unicode.ToUpper(c)) + s[i+utf8.RuneLen(c):]
		}
	}
	return s
}
