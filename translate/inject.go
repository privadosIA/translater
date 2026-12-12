package translate

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/privadosIA/translater/character"
)

// injectorSet son los inyectores del personaje, con sus comodines ya analizados.
type injectorSet struct {
	prefix, middle, suffix []character.Template
}

func compileInjectors(c *character.Character, tpl *templates) (*injectorSet, error) {
	parse := func(list []string) ([]character.Template, error) {
		out := make([]character.Template, 0, len(list))
		for _, text := range list {
			t, err := tpl.parse(text, false)
			if err != nil {
				return nil, err
			}
			out = append(out, t)
		}
		return out, nil
	}
	var (
		set injectorSet
		err error
	)
	if set.prefix, err = parse(c.Injectors.Prefix); err != nil {
		return nil, err
	}
	if set.middle, err = parse(c.Injectors.Middle); err != nil {
		return nil, err
	}
	if set.suffix, err = parse(c.Injectors.Suffix); err != nil {
		return nil, err
	}
	return &set, nil
}

// density es cuántos inyectores se insertan en cada nivel de intensidad.
//
// En los niveles 1 y 2 la decisión es sobre el texto entero (el prefijo va a la
// primera frase y el sufijo a la última); desde el 3, se decide por frase.
type density struct {
	perText bool
	// oneOf: como mucho un inyector en todo el texto, prefijo o sufijo.
	oneOf bool
	// any es la probabilidad de insertar un inyector cuando oneOf es true.
	any float64
	// prefix y suffix son las probabilidades de cada tipo.
	prefix, suffix float64
	// middleMax es el máximo de inyectores intermedios por frase y middleP la
	// probabilidad de cada uno.
	middleMax int
	middleP   float64
}

// Número esperado de inyectores por frase, con las tres listas rellenas: 0,5;
// 0,8; 0,9; 1,5 y 2,5. Crece en cada nivel.
var densities = [6]density{
	1: {perText: true, oneOf: true, any: 0.5},
	2: {perText: true, prefix: 0.4, suffix: 0.4},
	3: {prefix: 0.25, suffix: 0.35, middleMax: 1, middleP: 0.3},
	4: {prefix: 0.4, suffix: 0.5, middleMax: 1, middleP: 0.6},
	5: {prefix: 0.6, suffix: 0.7, middleMax: 2, middleP: 0.6},
}

// plan es lo que se va a insertar en una frase.
type plan struct {
	prefix, suffix string
	middles        []middle
}

type middle struct {
	pos  int // desplazamiento, en bytes, de la frase original donde empieza la palabra siguiente
	text string
}

// inject inserta los inyectores de estilo según la intensidad.
func (r *run) inject(s string) string {
	sents := sentenceBounds(s)
	if len(sents) == 0 {
		return s
	}
	set := r.t.inj
	d := densities[r.intensity]
	plans := make([]plan, len(sents))

	if d.perText {
		first, last := &plans[0], &plans[len(plans)-1]
		switch {
		case d.oneOf:
			if r.rng.Float64() < d.any {
				if r.rng.IntN(2) == 0 {
					first.prefix = r.pickInjector(set.prefix)
				} else {
					last.suffix = r.pickInjector(set.suffix)
				}
			}
		default:
			if len(set.prefix) > 0 && r.rng.Float64() < d.prefix {
				first.prefix = r.pickInjector(set.prefix)
			}
			if len(set.suffix) > 0 && r.rng.Float64() < d.suffix {
				last.suffix = r.pickInjector(set.suffix)
			}
		}
	} else {
		for i, b := range sents {
			p := &plans[i]
			if len(set.prefix) > 0 && r.rng.Float64() < d.prefix {
				p.prefix = r.pickInjector(set.prefix)
			}
			if len(set.suffix) > 0 && r.rng.Float64() < d.suffix {
				p.suffix = r.pickInjector(set.suffix)
			}
			p.middles = r.planMiddles(s[b.start:b.end], set.middle, d)
		}
	}

	var out strings.Builder
	last := 0
	for i, b := range sents {
		out.WriteString(s[last:b.start])
		out.WriteString(r.decorate(s[b.start:b.end], plans[i]))
		last = b.end
	}
	out.WriteString(s[last:])
	return out.String()
}

// pickInjector elige un inyector de la lista y expande sus comodines. Si la
// lista está vacía devuelve "".
func (r *run) pickInjector(list []character.Template) string {
	if len(list) == 0 {
		return ""
	}
	t := list[0]
	if len(list) > 1 {
		t = list[r.rng.IntN(len(list))]
	}
	return r.t.tpl.expand(t, r.rng, false)
}

// planMiddles decide dónde van los inyectores intermedios de una frase.
func (r *run) planMiddles(sentence string, list []character.Template, d density) []middle {
	if d.middleMax == 0 || len(list) == 0 {
		return nil
	}
	gaps := middleGaps(sentence)
	var out []middle
	for k := 0; k < d.middleMax && len(gaps) > 0; k++ {
		if r.rng.Float64() >= d.middleP {
			continue
		}
		g := r.rng.IntN(len(gaps))
		out = append(out, middle{pos: gaps[g], text: r.pickInjector(list)})
		gaps = append(gaps[:g], gaps[g+1:]...)
	}
	return out
}

// middleGaps devuelve, para cada hueco interior de la frase, el desplazamiento
// donde empieza la palabra o el marcador siguiente. Un hueco es un tramo solo
// de espacios o tabuladores entre dos palabras o marcadores.
func middleGaps(sentence string) []int {
	tokens := wordBounds(sentence)
	for i, c := range sentence {
		if isMarker(c) {
			tokens = append(tokens, bounds{i, i + utf8.RuneLen(c)})
		}
	}
	sort.Slice(tokens, func(i, j int) bool { return tokens[i].start < tokens[j].start })

	var gaps []int
	for i := 0; i+1 < len(tokens); i++ {
		sep := sentence[tokens[i].end:tokens[i+1].start]
		if sep != "" && strings.TrimLeft(sep, " \t") == "" {
			gaps = append(gaps, tokens[i+1].start)
		}
	}
	return gaps
}

// decorate aplica a una frase lo planeado: primero los intermedios (sus
// posiciones son de la frase original), después el sufijo y el prefijo.
func (r *run) decorate(sentence string, p plan) string {
	sort.Slice(p.middles, func(i, j int) bool { return p.middles[i].pos > p.middles[j].pos })
	for _, m := range p.middles {
		sentence = sentence[:m.pos] + m.text + " " + sentence[m.pos:]
	}
	if p.suffix != "" {
		sentence = addSuffix(sentence, p.suffix)
	}
	if p.prefix != "" {
		sentence = r.addPrefix(sentence, p.prefix)
	}
	return sentence
}

// endsSentence indica si s acaba en una marca de cierre de frase (. ! ? …),
// ignorando comillas y paréntesis de cierre.
func endsSentence(s string) bool {
	s = strings.TrimRightFunc(s, isCloser)
	r, _ := utf8.DecodeLastRuneInString(s)
	return isTerminator(r)
}

// finalPunctuation devuelve la puntuación final de una frase (marcas y cierres
// que contengan al menos una marca), o "" si no la tiene.
func finalPunctuation(sentence string) string {
	i := len(sentence)
	hasTerminator := false
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(sentence[:i])
		if !isTerminator(r) && !isCloser(r) {
			break
		}
		hasTerminator = hasTerminator || isTerminator(r)
		i -= n
	}
	if !hasTerminator {
		return ""
	}
	return sentence[i:]
}

// addSuffix añade un sufijo al final de una frase. Si el sufijo cierra frase
// (acaba en . ! ? …) va después de la puntuación; si no, antes de ella.
func addSuffix(sentence, suffix string) string {
	trail := finalPunctuation(sentence)
	body := sentence[:len(sentence)-len(trail)]
	if endsSentence(suffix) || strings.TrimSpace(body) == "" {
		return sentence + " " + suffix
	}
	return body + ", " + suffix + trail
}

// addPrefix antepone un prefijo a una frase. Si el prefijo no cierra frase, la
// primera letra de la frase pasa a minúscula (salvo con preserve_case en false).
func (r *run) addPrefix(sentence, prefix string) string {
	if !endsSentence(prefix) && r.t.char.Meta.KeepCase() {
		sentence = r.lowerInitial(sentence)
	}
	return prefix + " " + sentence
}

// lowerInitial pasa a minúscula la inicial de una frase. Si la frase empieza
// por una expresión sustituida, se marca para hacerlo al restaurarla. No toca
// siglas ni texto protegido.
func (r *run) lowerInitial(sentence string) string {
	for i, c := range sentence {
		switch {
		case isMarker(c):
			if sp := &r.spans[c-markerFirst]; sp.lexical && lowerableInitial(sp.text) {
				sp.lowerFirst = true
			}
			return sentence
		case unicode.IsLetter(c):
			if lowerableInitial(sentence[i:]) {
				return sentence[:i] + string(unicode.ToLower(c)) + sentence[i+utf8.RuneLen(c):]
			}
			return sentence
		}
	}
	return sentence
}

// lowerableInitial indica si la primera letra de s es una mayúscula que se
// puede bajar: no lo es en una sigla (dos mayúsculas seguidas).
func lowerableInitial(s string) bool {
	for i, c := range s {
		if !unicode.IsLetter(c) {
			continue
		}
		if !unicode.IsUpper(c) {
			return false
		}
		next, _ := utf8.DecodeRuneInString(s[i+utf8.RuneLen(c):])
		return !unicode.IsUpper(next)
	}
	return false
}
