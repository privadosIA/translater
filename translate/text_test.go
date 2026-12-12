package translate

import (
	"reflect"
	"testing"
)

func slices(s string, bs []bounds) []string {
	out := []string{}
	for _, b := range bs {
		out = append(out, s[b.start:b.end])
	}
	return out
}

func TestWordBounds(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", []string{}},
		{"hola amigo", []string{"hola", "amigo"}},
		{"Adiós, amigo", []string{"Adiós", "amigo"}},
		{"mañana será ñandú", []string{"mañana", "será", "ñandú"}},
		{"¿Qué tal?", []string{"Qué", "tal"}},
		{"anti-ciclón", []string{"anti", "ciclón"}},
		{"d'Artagnan y l’amour", []string{"d'Artagnan", "y", "l’amour"}},
		{"'hola' y rock'", []string{"hola", "y", "rock"}},
		{"mp3", []string{"mp"}},
		{"a\tb\nc", []string{"a", "b", "c"}},
	}
	for _, tt := range tests {
		if got := slices(tt.in, wordBounds(tt.in)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("wordBounds(%q) = %q, quería %q", tt.in, got, tt.want)
		}
	}
}

func TestSentenceBounds(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"vacío", "", []string{}},
		{"una sin puntuación", "quiero pan", []string{"quiero pan"}},
		{"tres frases", "Hola. ¿Vienes? Vale!", []string{"Hola.", "¿Vienes?", "Vale!"}},
		{"puntos suspensivos", "Pues... vale… ya", []string{"Pues...", "vale…", "ya"}},
		{"cierres tras la marca", `Dijo "vale." Y se fue.`, []string{`Dijo "vale."`, "Y se fue."}},
		{"salto de línea corta", "uno\ndos", []string{"uno", "dos"}},
		{"líneas vacías", "uno\n\n  \ndos.", []string{"uno", "dos."}},
		{"espacios alrededor", "  hola  ", []string{"hola"}},
		{"marca sin espacio no corta", "versión 1.2.3 vale.", []string{"versión 1.2.3 vale."}},
		{"marca doble", "¡Qué?! Sí.", []string{"¡Qué?!", "Sí."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := slices(tt.in, sentenceBounds(tt.in)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("sentenceBounds(%q) = %q, quería %q", tt.in, got, tt.want)
			}
		})
	}
}
