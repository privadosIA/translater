package translate

import (
	"errors"
	"fmt"

	"github.com/privadosIA/translater/character"
)

// ErrRuleDroppedText indica que una regla regex ha hecho desaparecer texto
// protegido o ya sustituido por el reemplazo léxico, p. ej. un patrón `^.*$`.
var ErrRuleDroppedText = errors.New("una regla ha descartado texto protegido o sustituido")

// compiledRule es una regla con su reemplazo ya analizado.
type compiledRule struct {
	rule    *character.RegexRule
	replace character.Template
}

func compileRules(c *character.Character, tpl *templates) ([]compiledRule, error) {
	rules := make([]compiledRule, 0, len(c.RegexRules))
	for i := range c.RegexRules {
		rule := &c.RegexRules[i]
		if rule.Regexp == nil {
			return nil, fmt.Errorf("regex_rules[%d] (%q): el patrón no está compilado; el personaje no está validado", i, rule.Name)
		}
		t, err := tpl.parse(rule.Replace, true)
		if err != nil {
			return nil, fmt.Errorf("regex_rules[%d] (%q): %w", i, rule.Name, err)
		}
		rules = append(rules, compiledRule{rule: rule, replace: t})
	}
	return rules, nil
}

// rules aplica las reglas regex en el orden del paquete, cada una sobre el
// resultado de la anterior.
func (r *run) rules(s string) (string, error) {
	for _, cr := range r.t.rules {
		if r.intensity < cr.rule.MinIntensity || cr.rule.Probability <= 0 {
			continue
		}
		before := markersIn(s)
		s = r.applyRule(cr, s)
		if !hasAllMarkers(s, before) {
			return "", fmt.Errorf("%w: regla %q", ErrRuleDroppedText, cr.rule.Name)
		}
	}
	return s, nil
}

// applyRule aplica una regla sobre las unidades de su ámbito.
func (r *run) applyRule(cr compiledRule, s string) string {
	switch cr.rule.Scope {
	case character.ScopeText:
		return r.substitute(cr, s)
	case character.ScopeSentence:
		return r.mapBounds(s, sentenceBounds(s), cr)
	default:
		return r.mapBounds(s, wordBounds(s), cr)
	}
}

// mapBounds aplica la regla a cada tramo de s y deja intacto lo que hay entre ellos.
func (r *run) mapBounds(s string, bs []bounds, cr compiledRule) string {
	var out []byte
	last := 0
	for _, b := range bs {
		out = append(out, s[last:b.start]...)
		out = append(out, r.substitute(cr, s[b.start:b.end])...)
		last = b.end
	}
	out = append(out, s[last:]...)
	return string(out)
}

// substitute aplica la regla a cada coincidencia de unit. Cada coincidencia se
// sortea con la probabilidad de la regla (sin tirar el dado si es 1).
func (r *run) substitute(cr compiledRule, unit string) string {
	matches := cr.rule.Regexp.FindAllStringSubmatchIndex(unit, -1)
	if matches == nil {
		return unit
	}
	var out []byte
	last := 0
	for _, m := range matches {
		if p := cr.rule.Probability; p < 1 && r.rng.Float64() >= p {
			continue
		}
		out = append(out, unit[last:m[0]]...)
		template := r.t.tpl.expand(cr.replace, r.rng, true)
		out = cr.rule.Regexp.ExpandString(out, template, unit, m)
		last = m[1]
	}
	out = append(out, unit[last:]...)
	return string(out)
}

// markersIn devuelve el conjunto de marcadores presentes en s.
func markersIn(s string) map[rune]bool {
	var set map[rune]bool
	for _, c := range s {
		if isMarker(c) {
			if set == nil {
				set = make(map[rune]bool)
			}
			set[c] = true
		}
	}
	return set
}

// hasAllMarkers indica si s conserva todos los marcadores de want.
func hasAllMarkers(s string, want map[rune]bool) bool {
	if len(want) == 0 {
		return true
	}
	have := markersIn(s)
	for m := range want {
		if !have[m] {
			return false
		}
	}
	return true
}
