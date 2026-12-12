package translate

import (
	"strings"
	"testing"

	"github.com/privadosIA/translater/character"
)

// mkChar construye un personaje válido a partir de los bloques JSON indicados
// (sin llaves exteriores). metaExtra se añade al bloque meta.
func mkChar(t *testing.T, defaultIntensity int, metaExtra, blocks string) *character.Character {
	t.Helper()
	var b strings.Builder
	b.WriteString(`{"schema_version": 1, "meta": {"id": "x", "name": "X", "description": "d", "default_intensity": `)
	b.WriteString(string(rune('0' + defaultIntensity)))
	b.WriteString(metaExtra)
	b.WriteString(`}`)
	if blocks != "" {
		b.WriteString(", " + blocks)
	}
	b.WriteString(`}`)
	c, err := character.Parse("test.json", []byte(b.String()))
	if err != nil {
		t.Fatalf("personaje de prueba inválido: %v\n%s", err, b.String())
	}
	return c
}

// mkTr construye un traductor para un personaje de prueba con intensidad por defecto 3.
func mkTr(t *testing.T, blocks string) *Translator {
	t.Helper()
	return mkTrMeta(t, "", blocks)
}

func mkTrMeta(t *testing.T, metaExtra, blocks string) *Translator {
	t.Helper()
	tr, err := New(mkChar(t, 3, metaExtra, blocks))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return tr
}

func seed(n uint64) *uint64 { return &n }

// mustTranslate traduce con semilla fija y falla el test si hay error.
func mustTranslate(t *testing.T, tr *Translator, text string, intensity int, s uint64) string {
	t.Helper()
	got, err := tr.Translate(text, Options{Intensity: intensity, Seed: seed(s)})
	if err != nil {
		t.Fatalf("Translate(%q): %v", text, err)
	}
	return got
}
