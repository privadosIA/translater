package character

import (
	"os"
	"strings"
	"testing"
)

// docExample devuelve el primer bloque ```json que sigue al encabezado dado.
func docExample(t *testing.T, doc, heading string) string {
	t.Helper()
	_, afterHeading, ok := strings.Cut(doc, heading+"\n")
	if !ok {
		t.Fatalf("la guía no tiene el encabezado %q", heading)
	}
	_, afterFence, ok := strings.Cut(afterHeading, "```json\n")
	if !ok {
		t.Fatalf("no hay bloque json tras %q", heading)
	}
	block, _, ok := strings.Cut(afterFence, "\n```")
	if !ok {
		t.Fatalf("el bloque json tras %q no se cierra", heading)
	}
	return block
}

// TestDocMinimalExample garantiza que el ejemplo mínimo de la guía del formato
// es un paquete válido y no se desincroniza con las reglas de validación.
func TestDocMinimalExample(t *testing.T) {
	doc, err := os.ReadFile("../docs/formato-personaje.md")
	if err != nil {
		t.Fatalf("leer la guía: %v", err)
	}
	example := docExample(t, string(doc), "## Ejemplo mínimo")

	c, err := Parse("formato-personaje.md", []byte(example))
	if err != nil {
		t.Fatalf("el ejemplo mínimo de la guía no es válido: %v", err)
	}
	if c.Meta.ID != "yoda" {
		t.Errorf("meta.id = %q, quería yoda", c.Meta.ID)
	}
	if len(c.DirectMap) != 0 || len(c.Wildcards) != 0 || len(c.RegexRules) != 0 || !c.Injectors.Empty() {
		t.Errorf("los bloques de transformación deberían estar vacíos: %+v", c)
	}
}
