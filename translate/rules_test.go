package translate

import (
	"errors"
	"strings"
	"testing"
)

// rule construye el JSON de un bloque regex_rules con una sola regla.
func rule(name, pattern, replace, extra string) string {
	r := `{"name": "` + name + `", "pattern": "` + pattern + `", "replace": "` + replace + `"`
	if extra != "" {
		r += ", " + extra
	}
	return r + `}`
}

func TestRuleThreshold(t *testing.T) {
	tr := mkTr(t, `"regex_rules": [`+rule("r", "a", "b", `"min_intensity": 3`)+`]`)
	tests := []struct {
		intensity int
		want      string
	}{
		{1, "a"}, {2, "a"}, {3, "b"}, {4, "b"}, {5, "b"},
	}
	for _, tt := range tests {
		if got := mustTranslate(t, tr, "a", tt.intensity, 1); got != tt.want {
			t.Errorf("intensidad %d: %q, quería %q", tt.intensity, got, tt.want)
		}
	}
}

func TestRuleProbabilityZeroAndOne(t *testing.T) {
	tr := mkTr(t, `"regex_rules": [`+
		rule("nunca", "a", "A", `"probability": 0`)+`, `+
		rule("siempre", "x", "y", `"probability": 1`)+`]`)
	for s := uint64(0); s < 50; s++ {
		if got := mustTranslate(t, tr, "a x", 3, s); got != "a y" {
			t.Fatalf("semilla %d: %q, quería \"a y\"", s, got)
		}
	}
}

func TestRuleProbabilityIntermediate(t *testing.T) {
	tr := mkTr(t, `"regex_rules": [`+rule("r", "a", "b", `"probability": 0.5`)+`]`)
	applied, skipped := 0, 0
	for s := uint64(0); s < 100; s++ {
		got := mustTranslate(t, tr, "a", 3, s)
		switch got {
		case "b":
			applied++
		case "a":
			skipped++
		default:
			t.Fatalf("resultado inesperado %q", got)
		}
		if again := mustTranslate(t, tr, "a", 3, s); again != got {
			t.Fatalf("semilla %d no es reproducible", s)
		}
	}
	if applied < 20 || skipped < 20 {
		t.Errorf("con probabilidad 0,5 y 100 semillas: aplicada %d, no aplicada %d", applied, skipped)
	}
}

func TestRuleProbabilityIsPerMatch(t *testing.T) {
	tr := mkTr(t, `"regex_rules": [`+rule("r", "a", "b", `"probability": 0.5, "scope": "text"`)+`]`)
	mixed := false
	for s := uint64(0); s < 100 && !mixed; s++ {
		got := mustTranslate(t, tr, "aaaaaaaa", 3, s)
		mixed = strings.Contains(got, "a") && strings.Contains(got, "b")
	}
	if !mixed {
		t.Error("cada coincidencia debería sortearse por separado: nunca salió un resultado mezclado")
	}
}

func TestRulesApplyInOrder(t *testing.T) {
	tr := mkTr(t, `"regex_rules": [`+rule("uno", "a", "b", "")+`, `+rule("dos", "b", "c", "")+`]`)
	if got := mustTranslate(t, tr, "a", 3, 1); got != "c" {
		t.Errorf("a -> %q, quería c", got)
	}
	inv := mkTr(t, `"regex_rules": [`+rule("dos", "b", "c", "")+`, `+rule("uno", "a", "b", "")+`]`)
	if got := mustTranslate(t, inv, "a", 3, 1); got != "b" {
		t.Errorf("con el orden invertido a -> %q, quería b", got)
	}
}

func TestRuleScopes(t *testing.T) {
	tests := []struct {
		name   string
		blocks string
		in     string
		want   string
	}{
		{
			name:   "palabra",
			blocks: rule("r", `(\\w+)ar\\b`, `${1}arl`, ""),
			in:     "amar y cantar",
			want:   "amarl y cantarl",
		},
		{
			name:   "frase",
			blocks: rule("r", `^(.*)\\?$`, `${1}, fistro?`, `"scope": "sentence"`),
			in:     "¿Vienes? ¿Vas?",
			want:   "¿Vienes, fistro? ¿Vas, fistro?",
		},
		{
			name:   "texto",
			blocks: rule("r", `^(.*)\\?$`, `${1}, fistro?`, `"scope": "text"`),
			in:     "¿Vienes? ¿Vas?",
			want:   "¿Vienes? ¿Vas, fistro?",
		},
		{
			name:   "palabra: el patrón no cruza palabras",
			blocks: rule("r", `a b`, "X", ""),
			in:     "a b",
			want:   "a b",
		},
		{
			name:   "frase: patrón con varias palabras",
			blocks: rule("r", `no puedo`, "no puedor", `"scope": "sentence"`),
			in:     "Es que no puedo ir.",
			want:   "Es que no puedor ir.",
		},
		{
			name:   "grupo con nombre",
			blocks: rule("r", `(?P<w>\\w+)o\\b`, `${w}ito`, ""),
			in:     "pato",
			want:   "patito",
		},
		{
			name:   "grupo numerado sin llaves",
			blocks: rule("r", `(h)ola`, `$1-ello`, ""),
			in:     "hola",
			want:   "h-ello",
		},
		{
			name:   "dólar literal",
			blocks: rule("r", `precio`, `precio $$`, ""),
			in:     "precio",
			want:   "precio $",
		},
		{
			name:   "replace vacío borra",
			blocks: rule("r", `,? ?por favor`, "", `"scope": "sentence"`),
			in:     "Ven, por favor.",
			want:   "Ven.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := mkTr(t, `"regex_rules": [`+tt.blocks+`]`)
			if got := mustTranslate(t, tr, tt.in, 3, 1); got != tt.want {
				t.Errorf("Translate(%q) = %q, quería %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRuleWildcardsInReplace(t *testing.T) {
	tr := mkTr(t, `"regex_rules": [`+rule("r", `\\bgracias\\b`, `gracias, {apelativo}`, "")+`],
		"wildcards": {"apelativo": ["fistro"]}`)
	if got := mustTranslate(t, tr, "gracias", 3, 1); got != "gracias, fistro" {
		t.Errorf("%q", got)
	}

	// Un `$` dentro de un elemento no se interpreta como grupo de captura.
	tr = mkTr(t, `"regex_rules": [`+rule("r", `(a)`, `${1}{moneda}`, "")+`],
		"wildcards": {"moneda": ["$1"]}`)
	if got := mustTranslate(t, tr, "a", 3, 1); got != "a$1" {
		t.Errorf("elemento con dólar: %q, quería a$1", got)
	}
}

func TestRuleSkipsLexicalOutput(t *testing.T) {
	tr := mkTr(t, `"direct_map": {"hola": "jarl"}, "regex_rules": [`+rule("r", `^jarl$`, "X", "")+`]`)
	if got := mustTranslate(t, tr, "hola jarl", 3, 1); got != "jarl X" {
		t.Errorf("%q, quería \"jarl X\"", got)
	}
}

func TestRuleDroppingProtectedTextFails(t *testing.T) {
	tr := mkTr(t, `"regex_rules": [`+rule("devora", `^.*$`, "x", `"scope": "text"`)+`]`)
	got, err := tr.Translate("Mira https://example.org ya", Options{Seed: seed(1)})
	if !errors.Is(err, ErrRuleDroppedText) {
		t.Fatalf("error = %v, quería ErrRuleDroppedText", err)
	}
	if !strings.Contains(err.Error(), `"devora"`) {
		t.Errorf("el error debe nombrar la regla: %v", err)
	}
	if got != "" {
		t.Errorf("con error no debe devolverse texto: %q", got)
	}
}

func TestRuleDroppingLexicalOutputFails(t *testing.T) {
	tr := mkTr(t, `"direct_map": {"hola": "jarl"}, "regex_rules": [`+rule("devora", `^.*$`, "x", `"scope": "text"`)+`]`)
	if _, err := tr.Translate("hola", Options{Seed: seed(1)}); !errors.Is(err, ErrRuleDroppedText) {
		t.Errorf("error = %v, quería ErrRuleDroppedText", err)
	}
}

func TestRuleKeepingProtectedTextIsFine(t *testing.T) {
	tr := mkTr(t, `"regex_rules": [`+rule("ok", `^(.*)$`, `${1}!`, `"scope": "text"`)+`]`)
	if got := mustTranslate(t, tr, "Mira https://example.org ya", 3, 1); got != "Mira https://example.org ya!" {
		t.Errorf("%q", got)
	}
}

func TestNewRejectsUncompiledRule(t *testing.T) {
	c := mkChar(t, 3, "", `"regex_rules": [`+rule("r", "a", "b", "")+`]`)
	c.RegexRules[0].Regexp = nil // como un personaje sin validar
	if _, err := New(c); err == nil {
		t.Error("New debería rechazar una regla sin compilar")
	}
}
