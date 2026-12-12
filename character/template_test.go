package character

import (
	"reflect"
	"testing"
)

func TestParseTemplateParts(t *testing.T) {
	lit := func(s string) Part { return Part{Literal: s} }
	cat := func(s string) Part { return Part{Category: s} }

	tests := []struct {
		name         string
		text         string
		regexReplace bool
		want         Template
	}{
		{name: "vacío", text: ""},
		{name: "solo literal", text: "hola", want: Template{lit("hola")}},
		{name: "literal y categoría", text: "hola {apelativo}, adiós", want: Template{lit("hola "), cat("apelativo"), lit(", adiós")}},
		{name: "llaves escapadas se convierten", text: "{{json}}", want: Template{lit("{json}")}},
		{name: "llave triple", text: "{{{a}}}", want: Template{lit("{"), cat("a"), lit("}")}},
		{name: "UTF-8 intacto", text: "mañana {a} ¿qué?", want: Template{lit("mañana "), cat("a"), lit(" ¿qué?")}},
		{name: "grupos de regexp se conservan", text: "${1}$$ {a}", regexReplace: true, want: Template{lit("${1}$$ "), cat("a")}},
		{name: "$ suelto en replace", text: "$1{a}", regexReplace: true, want: Template{lit("$1"), cat("a")}},
		{name: "${x} fuera de replace es comodín", text: "${x}", want: Template{lit("$"), cat("x")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTemplate(tt.text, tt.regexReplace)
			if err != nil {
				t.Fatalf("ParseTemplate: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseTemplate(%q) = %#v, quería %#v", tt.text, got, tt.want)
			}
		})
	}
}
