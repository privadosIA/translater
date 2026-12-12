package translate

import (
	"errors"
	"strings"
	"testing"
)

func TestProtectSpans(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string // textos protegidos, en orden
	}{
		{name: "sin nada que proteger", in: "hola amigo"},
		{name: "URL https", in: "Mira https://example.org/hola amigo", want: []string{"https://example.org/hola"}},
		{name: "URL con www", in: "ve a www.example.org ya", want: []string{"www.example.org"}},
		{name: "URL sin la puntuación final", in: "Entra en https://example.org/x.", want: []string{"https://example.org/x"}},
		{name: "URL entre paréntesis", in: "(ver https://example.org/x)", want: []string{"https://example.org/x"}},
		{name: "correo", in: "Escribe a ana.perez@example.org hoy", want: []string{"ana.perez@example.org"}},
		{name: "correo con punto final", in: "Es ana@example.org.", want: []string{"ana@example.org"}},
		{name: "número", in: "Tengo 100 amigos", want: []string{"100"}},
		{name: "número decimal", in: "Cuesta 3,50 o 3.5", want: []string{"3,50", "3.5"}},
		{name: "número al final de frase", in: "Son 100.", want: []string{"100"}},
		{name: "varios", in: "a 1 b https://x.org c a@b.es", want: []string{"1", "https://x.org", "a@b.es"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &run{t: mkTr(t, ""), rng: newRNG(seed(1)), intensity: 3}
			masked, err := r.protect(tt.in)
			if err != nil {
				t.Fatalf("protect: %v", err)
			}
			var got []string
			for _, sp := range r.spans {
				got = append(got, sp.text)
			}
			if strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("tramos = %q, quería %q", got, tt.want)
			}
			for _, w := range tt.want {
				if strings.Contains(masked, w) {
					t.Errorf("el texto enmascarado aún contiene %q: %q", w, masked)
				}
			}
			if back := r.restore(masked); back != tt.in {
				t.Errorf("restore = %q, quería %q", back, tt.in)
			}
		})
	}
}

func TestProtectedTextSurvivesTranslate(t *testing.T) {
	tr := mkTr(t, "")
	for _, in := range []string{
		"Mira https://example.org/hola amigo",
		"Escribe a ana.perez@example.org",
		"Tengo 100 amigos",
	} {
		if got := mustTranslate(t, tr, in, 3, 1); got != in {
			t.Errorf("Translate(%q) = %q, quería el mismo texto", in, got)
		}
	}
}

func TestReservedRunesRejected(t *testing.T) {
	tr := mkTr(t, "")
	_, err := tr.Translate("hola \U000F0005 amigo", Options{Seed: seed(1)})
	if !errors.Is(err, ErrReservedRune) {
		t.Errorf("error = %v, quería ErrReservedRune", err)
	}
}

func TestNormalize(t *testing.T) {
	bom := string(rune(0xFEFF))
	tests := []struct{ name, in, want string }{
		{"CRLF", "a\r\nb", "a\nb"},
		{"CR", "a\rb", "a\nb"},
		{"LF intacto", "a\nb", "a\nb"},
		{"BOM inicial", bom + "hola", "hola"},
		{"sin cambios", "hola mañana", "hola mañana"},
	}
	for _, tt := range tests {
		if got := normalize(tt.in); got != tt.want {
			t.Errorf("%s: normalize(%q) = %q, quería %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestTranslateKeepsShape(t *testing.T) {
	tr := mkTr(t, "")
	tests := []struct{ name, in, want string }{
		{"dos líneas", "uno\ndos", "uno\ndos"},
		{"CRLF pasa a LF", "uno\r\ndos", "uno\ndos"},
		{"espacios y puntuación", "  ¿Qué  tal?   ¡Bien!  ", "  ¿Qué  tal?   ¡Bien!  "},
		{"tildes y eñe", "mañana será día de adiós", "mañana será día de adiós"},
	}
	for _, tt := range tests {
		if got := mustTranslate(t, tr, tt.in, 3, 1); got != tt.want {
			t.Errorf("%s: Translate(%q) = %q, quería %q", tt.name, tt.in, got, tt.want)
		}
	}
}
