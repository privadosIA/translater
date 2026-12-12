package translate

import (
	"errors"
	"strings"
	"testing"
)

func TestIntensityDefaultsToCharacter(t *testing.T) {
	c := mkChar(t, 4, "", `"injectors": {"prefix": ["a"], "suffix": ["b"], "middle": ["c"]}`)
	tr, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	for s := uint64(0); s < 30; s++ {
		def, err := tr.Translate("Quiero pan caliente. Vale.", Options{Seed: seed(s)})
		if err != nil {
			t.Fatal(err)
		}
		explicit, err := tr.Translate("Quiero pan caliente. Vale.", Options{Intensity: 4, Seed: seed(s)})
		if err != nil {
			t.Fatal(err)
		}
		if def != explicit {
			t.Fatalf("semilla %d: por defecto %q != intensidad 4 %q", s, def, explicit)
		}
	}
}

func TestIntensityOutOfRange(t *testing.T) {
	tr := mkTr(t, "")
	for _, n := range []int{-1, 6, 100} {
		got, err := tr.Translate("hola", Options{Intensity: n})
		if !errors.Is(err, ErrIntensity) {
			t.Errorf("intensidad %d: error = %v, quería ErrIntensity", n, err)
		}
		if got != "" {
			t.Errorf("intensidad %d: con error no debe devolverse texto, hay %q", n, got)
		}
	}
	if _, err := tr.Translate("hola", Options{Intensity: 6}); err == nil || !containsAll(err.Error(), "1 y 5") {
		t.Errorf("el error debe indicar el rango, hay %v", err)
	}
}

func TestEmptyText(t *testing.T) {
	tr := mkTr(t, `"injectors": {"suffix": ["fistro"]}`)
	got, err := tr.Translate("", Options{Intensity: 5, Seed: seed(1)})
	if err != nil || got != "" {
		t.Errorf("Translate(\"\") = %q, %v; quería \"\", nil", got, err)
	}
}

func TestSameSeedSameResult(t *testing.T) {
	tr := mkTr(t, `"injectors": {"prefix": ["a"], "suffix": ["b"], "middle": ["c"]}`)
	text := "Quiero pan caliente. ¿Vienes? Vale!"
	for s := uint64(0); s < 30; s++ {
		a := mustTranslate(t, tr, text, 5, s)
		b := mustTranslate(t, tr, text, 5, s)
		if a != b {
			t.Fatalf("semilla %d: %q != %q", s, a, b)
		}
	}
}

func TestNewRejectsInvalidTemplates(t *testing.T) {
	c := mkChar(t, 3, "", `"wildcards": {"a": ["x"]}`)
	c.Wildcards["vacia"] = nil // personaje construido a mano, no validado
	if _, err := New(c); err == nil {
		t.Error("New debería rechazar una categoría vacía")
	}
}

func containsAll(s string, frags ...string) bool {
	for _, f := range frags {
		if !strings.Contains(s, f) {
			return false
		}
	}
	return true
}
