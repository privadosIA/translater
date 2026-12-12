package translate

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Los tramos que el resto del pipeline no debe tocar (texto protegido y lo ya
// sustituido por el reemplazo léxico) se cambian por un marcador de un solo
// carácter de uso privado y se restauran al final.
const (
	markerFirst = 0xF0000
	markerLast  = 0xFFFFD
)

func isMarker(r rune) bool { return r >= markerFirst && r <= markerLast }

// span es el texto que esconde un marcador.
type span struct {
	text string
	// lexical indica que viene del reemplazo léxico y no es texto protegido.
	lexical bool
	// lowerFirst pide pasar a minúscula su primera letra al restaurarlo, porque
	// un prefijo de inyector no cierra la frase.
	lowerFirst bool
}

// run es el estado de una traducción.
type run struct {
	t         *Translator
	rng       *rand.Rand
	intensity int
	spans     []span
}

// newMarker guarda text y devuelve el marcador que lo sustituye.
func (r *run) newMarker(text string) (rune, error) {
	if len(r.spans) > markerLast-markerFirst {
		return 0, fmt.Errorf("el texto tiene demasiados tramos protegidos (máximo %d)", markerLast-markerFirst+1)
	}
	r.spans = append(r.spans, span{text: text})
	return rune(markerFirst + len(r.spans) - 1), nil
}

// protectedRe reconoce, en una sola pasada y por este orden de prioridad, URL,
// correos y números.
var protectedRe = regexp.MustCompile(
	`(?i)(?:https?://|www\.)[^\s<>"]+` +
		`|[\p{L}\p{N}._%+\-]+@[\p{L}\p{N}.\-]+\.\p{L}{2,}` +
		`|\d+(?:[.,]\d+)*`)

// urlTrailing son los signos que, al final de una URL, son puntuación de la frase.
const urlTrailing = ".,;:!?)]}»”’'\""

// protect cambia por marcadores las URL, los correos y los números de s.
func (r *run) protect(s string) (string, error) {
	for _, c := range s {
		if isMarker(c) {
			return "", ErrReservedRune
		}
	}

	var b strings.Builder
	last := 0
	for _, m := range protectedRe.FindAllStringIndex(s, -1) {
		start, end := m[0], m[1]
		if isURL(s[start:end]) {
			end = start + len(strings.TrimRight(s[start:end], urlTrailing))
		}
		if end <= start {
			continue
		}
		mk, err := r.newMarker(s[start:end])
		if err != nil {
			return "", err
		}
		b.WriteString(s[last:start])
		b.WriteRune(mk)
		last = end
	}
	b.WriteString(s[last:])
	return b.String(), nil
}

func isURL(s string) bool {
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "www.")
}

// restore devuelve a s el texto que escondían sus marcadores.
func (r *run) restore(s string) string {
	var b strings.Builder
	for _, c := range s {
		if !isMarker(c) {
			b.WriteRune(c)
			continue
		}
		sp := r.spans[c-markerFirst]
		if sp.lowerFirst {
			b.WriteString(lowerFirstRune(sp.text))
		} else {
			b.WriteString(sp.text)
		}
	}
	return b.String()
}

// lowerFirstRune pasa a minúscula la primera letra de s.
func lowerFirstRune(s string) string {
	for i, c := range s {
		if unicode.IsLetter(c) {
			return s[:i] + string(unicode.ToLower(c)) + s[i+utf8.RuneLen(c):]
		}
	}
	return s
}
