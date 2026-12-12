// Package translate aplica un paquete de personaje a un texto.
//
// El motor es genérico: todo lo que cambia de un personaje a otro está en su
// [character.Character]. El pipeline es, en orden: normalización, texto
// protegido, reemplazo léxico (direct_map), reglas regex e inyección de estilo.
package translate

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/privadosIA/translater/character"
)

var (
	// ErrIntensity indica una intensidad fuera del rango de 1 a 5.
	ErrIntensity = errors.New("intensidad no válida")
	// ErrReservedRune indica que el texto contiene caracteres que el motor usa
	// internamente como marcadores (U+F0000 a U+FFFFD).
	ErrReservedRune = errors.New("el texto contiene caracteres reservados (U+F0000 a U+FFFFD)")
)

// Options son los parámetros de una traducción.
type Options struct {
	// Intensity va de 1 a 5. Cero usa meta.default_intensity del personaje.
	Intensity int
	// Seed fija el azar: con la misma semilla, la misma entrada da siempre el
	// mismo resultado. Nil significa azar distinto en cada llamada.
	Seed *uint64
}

// Translator traduce textos con un personaje concreto. Se construye una vez y
// es seguro usarlo desde varias goroutines a la vez.
type Translator struct {
	char *character.Character
	tpl  *templates
	lex  *lexIndex
	// rules son las reglas regex, en el orden del paquete.
	rules []compiledRule
	inj   *injectorSet
}

// New prepara un traductor para el personaje. Devuelve un error si sus
// plantillas son inválidas, lo que no ocurre con un personaje obtenido de
// [character.Parse] o de un [character.Catalog].
func New(c *character.Character) (*Translator, error) {
	tpl, err := compileTemplates(c)
	if err != nil {
		return nil, err
	}
	lex, err := buildLexIndex(c, tpl)
	if err != nil {
		return nil, err
	}
	rules, err := compileRules(c, tpl)
	if err != nil {
		return nil, err
	}
	inj, err := compileInjectors(c, tpl)
	if err != nil {
		return nil, err
	}
	return &Translator{char: c, tpl: tpl, lex: lex, rules: rules, inj: inj}, nil
}

// Translate devuelve text transformado al estilo del personaje.
func (t *Translator) Translate(text string, opts Options) (string, error) {
	intensity := opts.Intensity
	if intensity == 0 {
		intensity = t.char.Meta.DefaultIntensity
	}
	if intensity < 1 || intensity > 5 {
		return "", fmt.Errorf("%w: debe estar entre 1 y 5 (hay %d)", ErrIntensity, intensity)
	}
	if text == "" {
		return "", nil
	}

	r := &run{t: t, rng: newRNG(opts.Seed), intensity: intensity}

	text = normalize(text)
	text, err := r.protect(text)
	if err != nil {
		return "", err
	}
	text, err = r.lexical(text)
	if err != nil {
		return "", err
	}
	text, err = r.rules(text)
	if err != nil {
		return "", err
	}
	text = r.inject(text)
	return r.restore(text), nil
}

// newRNG crea el generador de una traducción. Con semilla es determinista.
func newRNG(seed *uint64) *rand.Rand {
	var s uint64
	if seed != nil {
		s = *seed
	} else {
		s = rand.Uint64()
	}
	return rand.New(rand.NewPCG(s, 0x9e3779b97f4a7c15))
}

// normalize unifica los saltos de línea a LF y quita una marca de orden de bytes inicial.
func normalize(s string) string {
	s = strings.TrimPrefix(s, string(rune(0xFEFF)))
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
}
