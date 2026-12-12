package translate

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/privadosIA/translater/character"
)

// templates son todos los textos con comodines del personaje, ya analizados.
type templates struct {
	wildcards character.Wildcards
}

// compileTemplates analiza las plantillas del personaje y comprueba que cada
// categoría referenciada existe y no está vacía.
func compileTemplates(c *character.Character) (*templates, error) {
	t := &templates{wildcards: c.Wildcards}
	for name, list := range c.Wildcards {
		if len(list) == 0 {
			return nil, fmt.Errorf("la categoría %q de wildcards está vacía", name)
		}
	}
	return t, nil
}

// expand construye el texto de una plantilla, eligiendo al azar un elemento de
// cada categoría. Con escapeDollar los elementos se preparan para pasar por
// [regexp.Regexp.Expand], donde `$` es especial.
func (t *templates) expand(tpl character.Template, rng *rand.Rand, escapeDollar bool) string {
	var b strings.Builder
	for _, p := range tpl {
		if p.Category == "" {
			b.WriteString(p.Literal)
			continue
		}
		list := t.wildcards[p.Category]
		pick := list[0]
		if len(list) > 1 {
			pick = list[rng.IntN(len(list))]
		}
		if escapeDollar {
			pick = strings.ReplaceAll(pick, "$", "$$")
		}
		b.WriteString(pick)
	}
	return b.String()
}

// parse analiza un texto con comodines y comprueba sus categorías.
func (t *templates) parse(text string, regexReplace bool) (character.Template, error) {
	tpl, err := character.ParseTemplate(text, regexReplace)
	if err != nil {
		return nil, err
	}
	for _, cat := range tpl.Categories() {
		if len(t.wildcards[cat]) == 0 {
			return nil, fmt.Errorf("la categoría %q no existe en wildcards", cat)
		}
	}
	return tpl, nil
}
