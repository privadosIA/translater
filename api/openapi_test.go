package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type doc = map[string]any

// loadContract lee el contrato incluido en el binario.
func loadContract(t *testing.T) doc {
	t.Helper()
	var d doc
	if err := json.Unmarshal(openAPIDocument, &d); err != nil {
		t.Fatalf("el contrato no es un JSON válido: %v", err)
	}
	return d
}

func asMap(v any) doc {
	m, _ := v.(doc)
	return m
}

var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

// operation es una operación del contrato.
type operation struct {
	Method, Path, ID string
	Spec             doc
}

func (o operation) key() string { return strings.ToUpper(o.Method) + " " + o.Path }

// operationsOf lista las operaciones del contrato.
func operationsOf(d doc) []operation {
	var out []operation
	paths := asMap(d["paths"])
	for _, p := range sortedKeys(paths) {
		item := asMap(paths[p])
		for _, m := range httpMethods {
			if spec, ok := item[m].(doc); ok {
				id, _ := spec["operationId"].(string)
				out = append(out, operation{Method: m, Path: p, ID: id, Spec: spec})
			}
		}
	}
	return out
}

func sortedKeys(m doc) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// --- 1.1 Forma del contrato ------------------------------------------------------

// collectRefs devuelve todos los valores de «$ref» que aparecen en v.
func collectRefs(v any, out *[]string) {
	switch x := v.(type) {
	case doc:
		for k, val := range x {
			if s, ok := val.(string); ok && k == "$ref" {
				*out = append(*out, s)
				continue
			}
			collectRefs(val, out)
		}
	case []any:
		for _, e := range x {
			collectRefs(e, out)
		}
	}
}

// resolveRef sigue una referencia local «#/a/b/c».
func resolveRef(d doc, ref string) (doc, bool) {
	if !strings.HasPrefix(ref, "#/") {
		return nil, false
	}
	var cur any = d
	for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		m, ok := cur.(doc)
		if !ok {
			return nil, false
		}
		if cur, ok = m[part]; !ok {
			return nil, false
		}
	}
	m, ok := cur.(doc)
	return m, ok
}

func TestContractIsAWellFormedOpenAPIDocument(t *testing.T) {
	d := loadContract(t)

	if v, _ := d["openapi"].(string); !strings.HasPrefix(v, "3.") {
		t.Errorf("openapi = %q, quería una versión 3.x", v)
	}
	if len(asMap(d["paths"])) == 0 {
		t.Fatal("el contrato no tiene paths")
	}
	if info := asMap(d["info"]); info["title"] == nil || info["version"] == nil {
		t.Error("info debe tener title y version")
	}

	var refs []string
	collectRefs(d, &refs)
	if len(refs) == 0 {
		t.Error("el contrato debería reutilizar esquemas con $ref")
	}
	for _, r := range refs {
		if _, ok := resolveRef(d, r); !ok {
			t.Errorf("la referencia %s no apunta a nada", r)
		}
	}

	ids := map[string]string{}
	ops := operationsOf(d)
	if len(ops) < 9 {
		t.Errorf("se esperaban al menos 9 operaciones, hay %d", len(ops))
	}
	for _, op := range ops {
		if op.ID == "" {
			t.Errorf("%s no tiene operationId", op.key())
		} else if prev, dup := ids[op.ID]; dup {
			t.Errorf("operationId %q repetido en %s y %s", op.ID, prev, op.key())
		}
		ids[op.ID] = op.key()
		if s, _ := op.Spec["summary"].(string); strings.TrimSpace(s) == "" {
			t.Errorf("%s no tiene summary", op.key())
		}
		if len(asMap(op.Spec["responses"])) == 0 {
			t.Errorf("%s no tiene respuestas", op.key())
		}
	}

	// El esquema de seguridad declarado existe y es HTTP bearer.
	scheme := asMap(asMap(asMap(d["components"])["securitySchemes"])["bearerAuth"])
	if scheme["type"] != "http" || scheme["scheme"] != "bearer" {
		t.Errorf("bearerAuth = %v, quería http bearer", scheme)
	}
	if servers, _ := d["servers"].([]any); len(servers) == 0 || asMap(servers[0])["url"] != "/" {
		t.Error("servers debe tener la URL relativa «/» para que «Try it out» funcione detrás de cualquier proxy")
	}
}

func TestProtectedOperationsDeclareBearerAuth(t *testing.T) {
	protected := map[string]bool{"checkCharacter": true, "createCharacter": true, "updateCharacter": true, "restoreCharacter": true}
	seen := map[string]bool{}
	for _, op := range operationsOf(loadContract(t)) {
		seen[op.ID] = true
		sec, _ := op.Spec["security"].([]any)
		hasBearer := len(sec) == 1 && asMap(sec[0])["bearerAuth"] != nil
		if protected[op.ID] && !hasBearer {
			t.Errorf("%s (%s) debe declarar bearerAuth", op.ID, op.key())
		}
		if !protected[op.ID] && len(sec) != 0 {
			t.Errorf("%s (%s) no debe declarar seguridad", op.ID, op.key())
		}
	}
	for id := range protected {
		if !seen[id] {
			t.Errorf("falta la operación %s", id)
		}
	}
}

// --- 1.2 Servir el contrato -------------------------------------------------------

func TestServesTheContract(t *testing.T) {
	for _, token := range []string{"", testToken} {
		env := newTestServer(t, func(c *Config) { c.Token = token })
		rec := env.get("/api/openapi.json")
		if rec.Code != http.StatusOK {
			t.Fatalf("token %q: código %d", token, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != jsonContentType {
			t.Errorf("Content-Type = %q", ct)
		}
		if !bytes.Equal(rec.Body.Bytes(), openAPIDocument) {
			t.Error("el cuerpo debe ser el contrato incluido en el binario")
		}
		var d doc
		if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
			t.Fatalf("no es JSON: %v", err)
		}
		if v, _ := d["openapi"].(string); !strings.HasPrefix(v, "3.") || len(asMap(d["paths"])) == 0 {
			t.Errorf("openapi = %q, paths = %d", v, len(asMap(d["paths"])))
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Error("falta nosniff")
		}
	}
}

func TestContractRouteOnlyAllowsGET(t *testing.T) {
	env := newTestServer(t)
	rec := env.do(request{method: "POST", path: "/api/openapi.json", body: "{}", header: map[string]string{"Content-Type": "application/json"}})
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET" {
		t.Errorf("código %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
}

// --- 1.3 Cobertura: rutas -----------------------------------------------------------

// aliasRoutes son rutas registradas que no necesitan entrada propia: con el id
// literal «check» se consulta y modifica un personaje con esa ruta, ya descrita
// por GET y PUT /api/characters/{id}.
var aliasRoutes = map[string]bool{"GET /api/characters/check": true, "PUT /api/characters/check": true}

// isDocsRoute reconoce las rutas de la propia documentación (el contrato y la
// página de Swagger UI): documentarse a sí mismas no aporta nada.
func isDocsRoute(pattern string) bool {
	return pattern == "/api/openapi.json" || pattern == "/api/docs" || strings.HasPrefix(pattern, "/api/docs/")
}

// routeProblems compara las rutas del servidor con las del contrato, en los dos sentidos.
func routeProblems(routes []Route, d doc) []string {
	var problems []string
	registered := map[string]bool{}
	paths := asMap(d["paths"])
	for _, r := range routes {
		if isDocsRoute(r.Pattern) {
			continue
		}
		for _, m := range r.Methods {
			key := m + " " + r.Pattern
			registered[key] = true
			if aliasRoutes[key] {
				continue
			}
			if asMap(paths[r.Pattern])[strings.ToLower(m)] == nil {
				problems = append(problems, "la ruta "+key+" está registrada pero el contrato no la describe")
			}
		}
	}
	for _, op := range operationsOf(d) {
		if !registered[op.key()] {
			problems = append(problems, "el contrato describe "+op.key()+" ("+op.ID+"), que el servidor no tiene")
		}
	}
	return problems
}

func TestContractCoversExactlyTheRegisteredRoutes(t *testing.T) {
	env := newTestServer(t)
	if problems := routeProblems(env.Routes(), loadContract(t)); len(problems) > 0 {
		t.Error(strings.Join(problems, "\n"))
	}
}

func TestRouteCoverageDetectsDrift(t *testing.T) {
	env := newTestServer(t)

	t.Run("ruta registrada sin documentar", func(t *testing.T) {
		d := loadContract(t)
		delete(asMap(d["paths"]), "/api/health")
		problems := strings.Join(routeProblems(env.Routes(), d), "\n")
		if !strings.Contains(problems, "GET /api/health") || !strings.Contains(problems, "registrada") {
			t.Errorf("debería nombrar GET /api/health: %q", problems)
		}
	})

	t.Run("método registrado sin documentar", func(t *testing.T) {
		d := loadContract(t)
		delete(asMap(asMap(d["paths"])["/api/characters/{id}"]), "put")
		if problems := strings.Join(routeProblems(env.Routes(), d), "\n"); !strings.Contains(problems, "PUT /api/characters/{id}") {
			t.Errorf("debería nombrar PUT /api/characters/{id}: %q", problems)
		}
	})

	t.Run("operación documentada que no existe", func(t *testing.T) {
		d := loadContract(t)
		asMap(d["paths"])["/api/inventada"] = doc{"get": doc{"operationId": "inventada", "summary": "x", "responses": doc{"200": doc{"description": "x"}}}}
		problems := strings.Join(routeProblems(env.Routes(), d), "\n")
		if !strings.Contains(problems, "GET /api/inventada") || !strings.Contains(problems, "inventada") {
			t.Errorf("debería nombrar la operación inventada: %q", problems)
		}
	})

	t.Run("una ruta nueva del servidor sin documentar", func(t *testing.T) {
		routes := append(env.Routes(), Route{Pattern: "/api/nueva", Methods: []string{"GET"}})
		if problems := strings.Join(routeProblems(routes, loadContract(t)), "\n"); !strings.Contains(problems, "GET /api/nueva") {
			t.Errorf("debería nombrar GET /api/nueva: %q", problems)
		}
	})
}

// --- 1.3 Cobertura: forma de las respuestas ---------------------------------------------

// schemaProblems es un comprobador mínimo de JSON Schema, justo lo que evita las
// desincronizaciones reales de una API: campos obligatorios que faltan y valores
// con otro tipo. Sigue $ref y allOf; entiende type, required, properties, items,
// enum, minimum y maximum.
func schemaProblems(d doc, schema doc, value any, path string) []string {
	if r, ok := schema["$ref"].(string); ok {
		target, found := resolveRef(d, r)
		if !found {
			return []string{path + ": referencia " + r + " sin resolver"}
		}
		return schemaProblems(d, target, value, path)
	}
	var problems []string
	if all, ok := schema["allOf"].([]any); ok {
		for _, part := range all {
			problems = append(problems, schemaProblems(d, asMap(part), value, path)...)
		}
	}

	typ, _ := schema["type"].(string)
	switch typ {
	case "object":
		obj, ok := value.(map[string]any)
		if !ok {
			return append(problems, fmt.Sprintf("%s: debería ser un objeto y es %T", path, value))
		}
		if req, ok := schema["required"].([]any); ok {
			for _, f := range req {
				if _, present := obj[f.(string)]; !present {
					problems = append(problems, fmt.Sprintf("%s: falta el campo obligatorio %q", path, f))
				}
			}
		}
		props := asMap(schema["properties"])
		for _, name := range sortedKeys(props) {
			if v, present := obj[name]; present {
				problems = append(problems, schemaProblems(d, asMap(props[name]), v, path+"."+name)...)
			}
		}
	case "array":
		arr, ok := value.([]any)
		if !ok {
			return append(problems, fmt.Sprintf("%s: debería ser una lista y es %T", path, value))
		}
		if items := asMap(schema["items"]); items != nil {
			for i, e := range arr {
				problems = append(problems, schemaProblems(d, items, e, path+"["+strconv.Itoa(i)+"]")...)
			}
		}
	case "string":
		s, ok := value.(string)
		if !ok {
			return append(problems, fmt.Sprintf("%s: debería ser texto y es %T", path, value))
		}
		if enum, ok := schema["enum"].([]any); ok {
			found := false
			for _, e := range enum {
				found = found || e == s
			}
			if !found {
				problems = append(problems, fmt.Sprintf("%s: %q no está entre los valores permitidos %v", path, s, enum))
			}
		}
	case "integer", "number":
		n, ok := value.(float64)
		if !ok {
			return append(problems, fmt.Sprintf("%s: debería ser un número y es %T", path, value))
		}
		if typ == "integer" && n != float64(int64(n)) {
			problems = append(problems, fmt.Sprintf("%s: debería ser un entero y es %v", path, n))
		}
		if min, ok := schema["minimum"].(float64); ok && n < min {
			problems = append(problems, fmt.Sprintf("%s: %v es menor que el mínimo %v", path, n, min))
		}
		if max, ok := schema["maximum"].(float64); ok && n > max {
			problems = append(problems, fmt.Sprintf("%s: %v es mayor que el máximo %v", path, n, max))
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			problems = append(problems, fmt.Sprintf("%s: debería ser verdadero o falso y es %T", path, value))
		}
	}
	return problems
}

func TestSchemaCheckerDetectsDrift(t *testing.T) {
	d := loadContract(t)
	schema := doc{"$ref": "#/components/schemas/CharacterDetail"}
	good := func() map[string]any {
		var v map[string]any
		if err := json.Unmarshal([]byte(`{"id":"a","name":"A","description":"d","default_intensity":3,"tags":[],"origin":"builtin",
			"avatar":"","sources":[],"preserve_case":true,"blocks":{"direct_map":1,"wildcards":0,"regex_rules":0,"injectors":0}}`), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if problems := schemaProblems(d, schema, good(), "cuerpo"); len(problems) != 0 {
		t.Fatalf("un cuerpo correcto no debería dar problemas: %v", problems)
	}

	tests := []struct {
		name   string
		change func(map[string]any)
		want   string
	}{
		{"falta un campo obligatorio", func(m map[string]any) { delete(m, "origin") }, `"origin"`},
		{"falta uno de un esquema compuesto", func(m map[string]any) { delete(m, "preserve_case") }, `"preserve_case"`},
		{"falta uno anidado", func(m map[string]any) { delete(m["blocks"].(map[string]any), "injectors") }, `cuerpo.blocks`},
		{"tipo incorrecto", func(m map[string]any) { m["default_intensity"] = "tres" }, "cuerpo.default_intensity"},
		{"booleano como texto", func(m map[string]any) { m["preserve_case"] = "sí" }, "cuerpo.preserve_case"},
		{"valor fuera de la enumeración", func(m map[string]any) { m["origin"] = "otro" }, "cuerpo.origin"},
		{"lista que es otra cosa", func(m map[string]any) { m["tags"] = "humor" }, "cuerpo.tags"},
		{"entero con decimales", func(m map[string]any) { m["default_intensity"] = 2.5 }, "cuerpo.default_intensity"},
		{"fuera de rango", func(m map[string]any) { m["default_intensity"] = float64(9) }, "cuerpo.default_intensity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := good()
			tt.change(v)
			problems := strings.Join(schemaProblems(d, schema, v, "cuerpo"), "\n")
			if !strings.Contains(problems, tt.want) {
				t.Errorf("debería nombrar %s y dice: %q", tt.want, problems)
			}
		})
	}
}

// --- 1.3 Cobertura: respuestas reales -------------------------------------------------------

// pathPattern convierte una ruta del contrato en una expresión que reconoce sus rutas concretas.
func pathPattern(p string) *regexp.Regexp {
	return regexp.MustCompile("^" + regexp.MustCompile(`\\\{[a-z]+\\\}`).ReplaceAllString(regexp.QuoteMeta(p), `[^/]+`) + "$")
}

// exercise es una petición de prueba a una operación del contrato.
type exercise struct {
	op      string // operationId
	status  int    // código que se espera
	method  string
	path    string
	body    string
	headers map[string]string
}

var jsonCT = map[string]string{"Content-Type": "application/json"}

func withAuth(h map[string]string) map[string]string {
	out := map[string]string{"Authorization": "Bearer " + testToken}
	for k, v := range h {
		out[k] = v
	}
	return out
}

// contractOutcome ejecuta e comprueba contra el contrato; devuelve los problemas.
func contractOutcome(d doc, ops map[string]operation, env *testEnv, e exercise, exercised map[string]bool) []string {
	op, ok := ops[e.op]
	if !ok {
		return []string{"el contrato no tiene la operación " + e.op}
	}
	if strings.ToUpper(op.Method) != e.method || !pathPattern(op.Path).MatchString(e.path) {
		return []string{fmt.Sprintf("%s: la petición %s %s no es de la operación %s (%s)", e.op, e.method, e.path, e.op, op.key())}
	}
	rec := env.do(request{method: e.method, path: e.path, body: e.body, header: e.headers})
	label := fmt.Sprintf("%s (%s) → %d", e.op, op.key(), rec.Code)
	if rec.Code != e.status {
		return []string{fmt.Sprintf("%s: se esperaba %d; cuerpo: %.120s", label, e.status, rec.Body.String())}
	}

	spec, documented := asMap(op.Spec["responses"])[strconv.Itoa(rec.Code)].(doc)
	if !documented {
		return []string{label + ": el contrato no documenta este código de respuesta"}
	}
	exercised[e.op+" "+strconv.Itoa(rec.Code)] = true
	if r, ok := spec["$ref"].(string); ok {
		spec, _ = resolveRef(d, r)
	}

	var problems []string
	for name := range asMap(spec["headers"]) {
		if rec.Header().Get(name) == "" {
			problems = append(problems, label+": falta la cabecera "+name+", que el contrato documenta")
		}
	}
	content := asMap(asMap(spec["content"])["application/json"])
	if content == nil {
		if rec.Body.Len() != 0 {
			problems = append(problems, label+": el contrato no declara cuerpo y la respuesta lo tiene")
		}
		return problems
	}
	var value any
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		return append(problems, label+": el cuerpo no es JSON: "+err.Error())
	}
	for _, p := range schemaProblems(d, asMap(content["schema"]), value, "cuerpo") {
		problems = append(problems, label+": "+p)
	}
	return problems
}

// unexercisable son respuestas documentadas que las pruebas no provocan, con el motivo.
var unexercisable = map[string]string{
	"translateText 422": "una regla que elimine todo el texto no se puede construir con un paquete válido de prueba; se cubre en translate",
}

func TestRealResponsesMatchTheContract(t *testing.T) {
	d := loadContract(t)
	ops := map[string]operation{}
	for _, op := range operationsOf(d) {
		ops[op.ID] = op
	}
	env := newTestServer(t)
	ro, _ := newReadOnly(t)
	exercised := map[string]bool{}

	big := strings.Repeat("a", MaxBodyBytes+1)
	yoda := testPack("yoda", `"direct_map": {"hola": "saludos"}`)
	badPkg := `{"schema_version": 1, "meta": {"id": "x", "name": "X", "description": "d", "default_intensity": 9}}`
	chiquitoV2 := testPack("chiquito", `"direct_map": {"hola": "otro"}`)

	// El orden importa: algunas peticiones preparan el estado de las siguientes.
	rw := []exercise{
		{"getHealth", 200, "GET", "/api/health", "", nil},
		{"listCharacters", 200, "GET", "/api/characters", "", nil},
		{"getCharacter", 200, "GET", "/api/characters/chiquito", "", nil},
		{"getCharacter", 404, "GET", "/api/characters/nada", "", nil},
		{"getCharacterPackage", 200, "GET", "/api/characters/chiquito/package", "", nil},
		{"getCharacterPackage", 404, "GET", "/api/characters/nada/package", "", nil},

		{"checkCharacter", 200, "POST", "/api/characters/check", yoda, withAuth(jsonCT)},
		{"checkCharacter", 200, "POST", "/api/characters/check", badPkg, withAuth(jsonCT)},
		{"checkCharacter", 401, "POST", "/api/characters/check", yoda, jsonCT},
		{"checkCharacter", 413, "POST", "/api/characters/check", big, withAuth(jsonCT)},
		{"checkCharacter", 415, "POST", "/api/characters/check", yoda, withAuth(map[string]string{"Content-Type": "text/plain"})},

		{"createCharacter", 201, "POST", "/api/characters", yoda, withAuth(jsonCT)},
		{"createCharacter", 409, "POST", "/api/characters", yoda, withAuth(jsonCT)},
		{"createCharacter", 422, "POST", "/api/characters", badPkg, withAuth(jsonCT)},
		{"createCharacter", 401, "POST", "/api/characters", yoda, jsonCT},
		{"createCharacter", 413, "POST", "/api/characters", big, withAuth(jsonCT)},
		{"createCharacter", 415, "POST", "/api/characters", yoda, withAuth(map[string]string{"Content-Type": "text/plain"})},

		{"updateCharacter", 200, "PUT", "/api/characters/chiquito", chiquitoV2, withAuth(jsonCT)},
		{"updateCharacter", 404, "PUT", "/api/characters/nada", testPack("nada", ""), withAuth(jsonCT)},
		{"updateCharacter", 422, "PUT", "/api/characters/chiquito", testPack("otro", ""), withAuth(jsonCT)},
		{"updateCharacter", 412, "PUT", "/api/characters/chiquito", chiquitoV2, withAuth(map[string]string{"Content-Type": "application/json", "If-Match": `"huella-vieja"`})},
		{"updateCharacter", 401, "PUT", "/api/characters/chiquito", chiquitoV2, jsonCT},
		{"updateCharacter", 413, "PUT", "/api/characters/chiquito", big, withAuth(jsonCT)},
		{"updateCharacter", 415, "PUT", "/api/characters/chiquito", chiquitoV2, withAuth(map[string]string{"Content-Type": "text/plain"})},

		{"restoreCharacter", 204, "DELETE", "/api/characters/chiquito/override", "", withAuth(nil)},
		{"restoreCharacter", 409, "DELETE", "/api/characters/chiquito/override", "", withAuth(nil)},
		{"restoreCharacter", 404, "DELETE", "/api/characters/nada/override", "", withAuth(nil)},
		{"restoreCharacter", 401, "DELETE", "/api/characters/chiquito/override", "", nil},

		{"translateText", 200, "POST", "/api/translate", `{"character": "chiquito", "text": "hola", "intensity": 3, "seed": 1}`, jsonCT},
		{"translateText", 200, "POST", "/api/translate", `{"character": "chiquito", "text": "hola"}`, jsonCT},
		{"translateText", 400, "POST", "/api/translate", `{"character": "chiquito", "text": "hola", "intensity": 9}`, jsonCT},
		{"translateText", 404, "POST", "/api/translate", `{"character": "nada", "text": "hola"}`, jsonCT},
		{"translateText", 413, "POST", "/api/translate", big, jsonCT},
		{"translateText", 415, "POST", "/api/translate", `{"character": "chiquito", "text": "hola"}`, map[string]string{"Content-Type": "text/plain"}},
	}
	// Servidor en solo lectura: las operaciones protegidas responden 403.
	readOnly := []exercise{
		{"checkCharacter", 403, "POST", "/api/characters/check", yoda, withAuth(jsonCT)},
		{"createCharacter", 403, "POST", "/api/characters", yoda, withAuth(jsonCT)},
		{"updateCharacter", 403, "PUT", "/api/characters/chiquito", chiquitoV2, withAuth(jsonCT)},
		{"restoreCharacter", 403, "DELETE", "/api/characters/chiquito/override", "", withAuth(nil)},
	}

	for _, e := range rw {
		for _, p := range contractOutcome(d, ops, env, e, exercised) {
			t.Error(p)
		}
	}
	for _, e := range readOnly {
		for _, p := range contractOutcome(d, ops, ro, e, exercised) {
			t.Error(p)
		}
	}

	// Todo código que el contrato documenta se ha provocado, salvo los justificados.
	for _, op := range ops {
		for status := range asMap(op.Spec["responses"]) {
			key := op.ID + " " + status
			if _, justified := unexercisable[key]; !exercised[key] && !justified {
				t.Errorf("el contrato documenta %s pero ninguna prueba lo provoca", key)
			}
		}
	}
}

func TestContractOutcomeDetectsAnAlteredAPIAndContract(t *testing.T) {
	d := loadContract(t)
	ops := map[string]operation{}
	for _, op := range operationsOf(d) {
		ops[op.ID] = op
	}
	env := newTestServer(t)
	listing := exercise{"getHealth", 200, "GET", "/api/health", "", nil}

	// El contrato exige un campo que la API no devuelve.
	altered := loadContract(t)
	health := asMap(asMap(asMap(altered["components"])["schemas"])["Health"])
	health["required"] = append(health["required"].([]any), "uptime")
	health["properties"].(doc)["uptime"] = doc{"type": "integer"}
	aops := map[string]operation{}
	for _, op := range operationsOf(altered) {
		aops[op.ID] = op
	}
	problems := strings.Join(contractOutcome(altered, aops, env, listing, map[string]bool{}), "\n")
	if !strings.Contains(problems, "getHealth") || !strings.Contains(problems, `"uptime"`) {
		t.Errorf("debería nombrar la operación y el campo: %q", problems)
	}

	// El contrato declara otro tipo para un campo.
	altered = loadContract(t)
	asMap(asMap(asMap(asMap(altered["components"])["schemas"])["Health"])["properties"])["characters"] = doc{"type": "string"}
	aops = map[string]operation{}
	for _, op := range operationsOf(altered) {
		aops[op.ID] = op
	}
	problems = strings.Join(contractOutcome(altered, aops, env, listing, map[string]bool{}), "\n")
	if !strings.Contains(problems, "cuerpo.characters") {
		t.Errorf("debería nombrar cuerpo.characters: %q", problems)
	}

	// La API responde un código que el contrato no documenta.
	altered = loadContract(t)
	delete(asMap(asMap(asMap(asMap(altered["paths"])["/api/characters/{id}"])["get"])["responses"]), "404")
	aops = map[string]operation{}
	for _, op := range operationsOf(altered) {
		aops[op.ID] = op
	}
	missing := exercise{"getCharacter", 404, "GET", "/api/characters/nada", "", nil}
	if problems := strings.Join(contractOutcome(altered, aops, env, missing, map[string]bool{}), "\n"); !strings.Contains(problems, "no documenta") {
		t.Errorf("debería avisar de un código sin documentar: %q", problems)
	}

	// Y el contrato sin alterar no da problemas con la misma petición.
	if problems := contractOutcome(d, ops, env, listing, map[string]bool{}); len(problems) != 0 {
		t.Errorf("el contrato correcto no debería dar problemas: %v", problems)
	}
}

// newReadOnly devuelve un servidor sin token, que responde 403 a las escrituras.
func newReadOnly(t *testing.T) (*testEnv, *httptest.ResponseRecorder) {
	t.Helper()
	return newTestServer(t, func(c *Config) { c.Token = "" }), nil
}
