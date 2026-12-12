package translate

import "testing"

func expandOf(t *testing.T, tr *Translator, text string, regexReplace bool, s uint64) string {
	t.Helper()
	tpl, err := tr.tpl.parse(text, regexReplace)
	if err != nil {
		t.Fatalf("parse(%q): %v", text, err)
	}
	return tr.tpl.expand(tpl, newRNG(seed(s)), regexReplace)
}

func TestExpandWildcard(t *testing.T) {
	tr := mkTr(t, `"wildcards": {"apelativo": ["fistro"]}`)
	if got := expandOf(t, tr, "gracias, {apelativo}", false, 1); got != "gracias, fistro" {
		t.Errorf("expand = %q", got)
	}
}

func TestExpandWildcardReproducible(t *testing.T) {
	tr := mkTr(t, `"wildcards": {"a": ["uno", "dos", "tres", "cuatro", "cinco"]}`)
	seen := map[string]bool{}
	for s := uint64(0); s < 60; s++ {
		first := expandOf(t, tr, "{a}", false, s)
		if again := expandOf(t, tr, "{a}", false, s); first != again {
			t.Fatalf("semilla %d no es reproducible: %q y %q", s, first, again)
		}
		seen[first] = true
	}
	if len(seen) < 3 {
		t.Errorf("con 60 semillas solo salen %d elementos distintos: %v", len(seen), seen)
	}
}

func TestExpandLiteralBraces(t *testing.T) {
	tr := mkTr(t, `"wildcards": {"json": ["no"]}`)
	if got := expandOf(t, tr, "{{json}}", false, 1); got != "{json}" {
		t.Errorf("expand = %q, quería {json}", got)
	}
}

func TestExpandElementIsNotReparsed(t *testing.T) {
	tr := mkTr(t, `"wildcards": {"a": ["{x}", "{{y}}"]}`)
	seen := map[string]bool{}
	for s := uint64(0); s < 40; s++ {
		seen[expandOf(t, tr, "{a}", false, s)] = true
	}
	for got := range seen {
		if got != "{x}" && got != "{{y}}" {
			t.Errorf("elemento reinterpretado: %q", got)
		}
	}
	if len(seen) != 2 {
		t.Errorf("deberían salir los dos elementos tal cual, salen %v", seen)
	}
}

func TestExpandEscapesDollarForRegex(t *testing.T) {
	tr := mkTr(t, `"wildcards": {"a": ["$1 euros"]}`)
	if got := expandOf(t, tr, "${n} {a}", true, 1); got != "${n} $$1 euros" {
		t.Errorf("expand = %q", got)
	}
	if got := expandOf(t, tr, "{a}", false, 1); got != "$1 euros" {
		t.Errorf("sin escape = %q", got)
	}
}

func TestParseRejectsUnknownCategory(t *testing.T) {
	tr := mkTr(t, "")
	if _, err := tr.tpl.parse("{nada}", false); err == nil {
		t.Error("una categoría inexistente debería ser un error")
	}
}
