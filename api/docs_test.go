package api

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// aliases son rutas registradas que no necesitan una entrada propia en la
// documentación: GET /api/characters/check es el detalle de un personaje cuyo
// id fuese «check», ya cubierto por GET /api/characters/{id}.
// GET /api/docs/{$} es solo la redirección de /api/docs/ a /api/docs, y PUT
// /api/characters/check modifica un personaje con ese id, cubierto por PUT
// /api/characters/{id}.
var aliases = map[string]bool{"GET /api/characters/check": true, "PUT /api/characters/check": true, "GET /api/docs/{$}": true}

// docRoute reconoce una fila de la tabla de rutas: | `GET /api/health` | ...
var docRoute = regexp.MustCompile("(?m)^\\| `([A-Z]+) (/api/[^`]+)`")

func TestEveryRouteIsDocumented(t *testing.T) {
	doc, err := os.ReadFile("../docs/api.md")
	if err != nil {
		t.Fatalf("leer docs/api.md: %v", err)
	}
	env := newTestServer(t)

	registered := map[string]bool{}
	for _, r := range env.Routes() {
		for _, m := range r.Methods {
			key := m + " " + r.Pattern
			registered[key] = true
			if aliases[key] {
				continue
			}
			if !strings.Contains(string(doc), "`"+key+"`") {
				t.Errorf("la ruta %s no aparece en docs/api.md", key)
			}
		}
	}
	if len(registered) < 6 {
		t.Errorf("se esperaban al menos 6 rutas registradas, hay %d", len(registered))
	}

	// Y al revés: nada documentado que no exista.
	for _, m := range docRoute.FindAllStringSubmatch(string(doc), -1) {
		if key := m[1] + " " + m[2]; !registered[key] {
			t.Errorf("docs/api.md documenta %s, que no existe", key)
		}
	}
}
