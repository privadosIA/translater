package translate

import (
	"testing"
)

func TestLexicalMatching(t *testing.T) {
	tests := []struct {
		name   string
		blocks string
		in     string
		want   string
	}{
		{
			name:   "palabra completa",
			blocks: `"direct_map": {"amigo": "fistro"}`,
			in:     "amigos y amigo",
			want:   "amigos y fistro",
		},
		{
			name:   "clave más larga primero",
			blocks: `"direct_map": {"no": "ez", "no puedo": "no puedor"}`,
			in:     "no puedo ir y no voy",
			want:   "no puedor ir y ez voy",
		},
		{
			name:   "sin distinguir mayúsculas",
			blocks: `"direct_map": {"hola": "jarl"}`,
			in:     "HOLA",
			want:   "JARL",
		},
		{
			name:   "tilde distinta",
			blocks: `"direct_map": {"adiós": "chao"}`,
			in:     "adios",
			want:   "adios",
		},
		{
			name:   "palabra con tilde al principio y al final",
			blocks: `"direct_map": {"adiós": "chao"}`,
			in:     "Adiós, amigo. ¡Adiós!",
			want:   "Chao, amigo. ¡Chao!",
		},
		{
			name:   "eñe",
			blocks: `"direct_map": {"mañana": "pronto"}`,
			in:     "hasta mañana",
			want:   "hasta pronto",
		},
		{
			name:   "varios espacios en una expresión",
			blocks: `"direct_map": {"no puedo": "no puedor"}`,
			in:     "no   puedo",
			want:   "no puedor",
		},
		{
			name:   "una expresión no cruza puntuación",
			blocks: `"direct_map": {"no puedo": "no puedor"}`,
			in:     "no, puedo",
			want:   "no, puedo",
		},
		{
			name:   "una expresión no cruza un salto de línea",
			blocks: `"direct_map": {"no puedo": "no puedor"}`,
			in:     "no\npuedo",
			want:   "no\npuedo",
		},
		{
			name:   "clave con guion",
			blocks: `"direct_map": {"anti-ciclón": "borrasca"}`,
			in:     "un anti-ciclón",
			want:   "un borrasca",
		},
		{
			name:   "URL con una palabra del diccionario",
			blocks: `"direct_map": {"hola": "jarl", "amigo": "fistro"}`,
			in:     "Mira https://example.org/hola amigo",
			want:   "Mira https://example.org/hola fistro",
		},
		{
			name:   "lo sustituido no se vuelve a sustituir",
			blocks: `"direct_map": {"a": "b", "b": "c"}`,
			in:     "a b",
			want:   "b c",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := mkTr(t, tt.blocks)
			if got := mustTranslate(t, tr, tt.in, 3, 1); got != tt.want {
				t.Errorf("Translate(%q) = %q, quería %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestLexicalAlternatives(t *testing.T) {
	tr := mkTr(t, `"direct_map": {"amigo": ["fistro", "pecador"]}`)
	seen := map[string]int{}
	for s := uint64(0); s < 50; s++ {
		got := mustTranslate(t, tr, "amigo", 3, s)
		if got != "fistro" && got != "pecador" {
			t.Fatalf("semilla %d: resultado inesperado %q", s, got)
		}
		seen[got]++
		if again := mustTranslate(t, tr, "amigo", 3, s); again != got {
			t.Fatalf("semilla %d no es reproducible: %q y %q", s, got, again)
		}
	}
	if len(seen) != 2 {
		t.Errorf("con 50 semillas deberían salir las dos alternativas, salen %v", seen)
	}
}

func TestLexicalSingleAlternativeNeverDraws(t *testing.T) {
	tr := mkTr(t, `"direct_map": {"amigo": "fistro"}`)
	for s := uint64(0); s < 20; s++ {
		if got := mustTranslate(t, tr, "amigo", 3, s); got != "fistro" {
			t.Fatalf("semilla %d: %q", s, got)
		}
	}
}

func TestLexicalWildcardsAndBraces(t *testing.T) {
	tr := mkTr(t, `"direct_map": {"gracias": "gracias, {apelativo}", "json": "{{json}}"}, "wildcards": {"apelativo": ["fistro"]}`)
	if got := mustTranslate(t, tr, "gracias", 3, 1); got != "gracias, fistro" {
		t.Errorf("comodín: %q", got)
	}
	if got := mustTranslate(t, tr, "json", 3, 1); got != "{json}" {
		t.Errorf("llaves literales: %q", got)
	}
}

func TestPreserveCase(t *testing.T) {
	blocks := `"direct_map": {"hola": "jarl", "no puedo": "no puedor", "y": "i", "adiós": "hasta luego, Lucas", "vaya": "¡diodenoo!"}`
	tr := mkTr(t, blocks)
	tests := []struct{ in, want string }{
		{"Hola", "Jarl"},
		{"HOLA", "JARL"},
		{"hola", "jarl"},
		{"hOLA", "jarl"},
		{"No puedo", "No puedor"},
		{"NO PUEDO", "NO PUEDOR"},
		{"Y", "I"},
		{"Adiós", "Hasta luego, Lucas"},
		{"ADIÓS", "HASTA LUEGO, LUCAS"},
		{"Vaya", "¡Diodenoo!"},
	}
	for _, tt := range tests {
		if got := mustTranslate(t, tr, tt.in, 3, 1); got != tt.want {
			t.Errorf("Translate(%q) = %q, quería %q", tt.in, got, tt.want)
		}
	}
}

func TestPreserveCaseDisabled(t *testing.T) {
	tr := mkTrMeta(t, `, "preserve_case": false`, `"direct_map": {"sí": "HIja'", "hola": "nuqneH"}`)
	for _, in := range []string{"Sí", "SÍ", "sí"} {
		if got := mustTranslate(t, tr, in, 3, 1); got != "HIja'" {
			t.Errorf("Translate(%q) = %q, quería HIja'", in, got)
		}
	}
	if got := mustTranslate(t, tr, "HOLA", 3, 1); got != "nuqneH" {
		t.Errorf("Translate(HOLA) = %q, quería nuqneH", got)
	}
}

func TestNewRejectsKeyWithoutWordEdges(t *testing.T) {
	c := mkChar(t, 3, "", `"direct_map": {"hola": "x"}`)
	c.DirectMap["¡hola!"] = []string{"y"}
	if _, err := New(c); err == nil {
		t.Error("una clave que no empieza y acaba en palabra debería rechazarse")
	}
}
