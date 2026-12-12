package translater_test

import (
	"slices"
	"testing"

	"github.com/privadosIA/translater"
	"github.com/privadosIA/translater/character"
)

func TestEmbeddedCharacters(t *testing.T) {
	cat, err := character.Load(character.Source{Name: "embebido", FS: translater.Characters()})
	if err != nil {
		t.Fatalf("los paquetes de serie deben ser válidos: %v", err)
	}

	list := cat.List()
	ids := make([]string, len(list))
	for i, c := range list {
		ids[i] = c.Meta.ID
	}
	for _, want := range []string{"chiquito", "eugenio", "klingon"} {
		if !slices.Contains(ids, want) {
			t.Errorf("falta %q en el catálogo: %v", want, ids)
		}
	}
	if !slices.IsSorted(ids) {
		t.Errorf("el catálogo no está ordenado por id: %v", ids)
	}

	for _, id := range []string{"chiquito", "eugenio", "klingon"} {
		t.Run(id, func(t *testing.T) {
			c, ok := cat.Get(id)
			if !ok {
				t.Fatalf("Get(%q) no encontrado", id)
			}
			if got, want := c.Meta.KeepCase(), id != "klingon"; got != want {
				t.Errorf("KeepCase() = %v, quería %v", got, want)
			}
			if len(c.Meta.Sources) == 0 {
				t.Error("el paquete de serie debe declarar al menos una fuente en meta.sources")
			}
			blocks := []struct {
				name  string
				empty bool
			}{
				{"direct_map", len(c.DirectMap) == 0},
				{"wildcards", len(c.Wildcards) == 0},
				{"regex_rules", len(c.RegexRules) == 0},
				{"injectors", c.Injectors.Empty()},
			}
			for _, b := range blocks {
				if b.empty {
					t.Errorf("el bloque %s está vacío", b.name)
				}
			}
			for _, r := range c.RegexRules {
				if r.Regexp == nil {
					t.Errorf("la regla %q no tiene la expresión compilada", r.Name)
				}
			}
		})
	}
}
