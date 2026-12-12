package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/privadosIA/translater/character"
)

const testToken = "token-de-prueba-0123456789"

// memStore es un almacén en memoria con un contador de llamadas.
type memStore struct {
	mu    sync.Mutex
	saved map[string][]byte
	err   error
}

func (m *memStore) Save(id string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	if m.saved == nil {
		m.saved = map[string][]byte{}
	}
	if _, ok := m.saved[id]; ok {
		return character.ErrExists
	}
	m.saved[id] = append([]byte(nil), data...)
	return nil
}

func (m *memStore) Replace(id string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	if m.saved == nil {
		m.saved = map[string][]byte{}
	}
	m.saved[id] = append([]byte(nil), data...)
	return nil
}

func (m *memStore) Remove(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	delete(m.saved, id)
	return nil
}

// testPack construye el JSON de un personaje válido con ese id.
func testPack(id string, blocks string) string {
	s := `{"schema_version": 1, "meta": {"id": "` + id + `", "name": "` + strings.ToUpper(id[:1]) + id[1:] +
		`", "description": "d", "default_intensity": 3}`
	if blocks != "" {
		s += ", " + blocks
	}
	return s + `}`
}

// testCatalog carga un catálogo con los personajes indicados.
func testCatalog(t *testing.T, ids ...string) *character.Catalog {
	t.Helper()
	fsys := fstest.MapFS{}
	for _, id := range ids {
		fsys[id+".json"] = &fstest.MapFile{Data: []byte(testPack(id, `"direct_map": {"hola": "jarl"}`))}
	}
	cat, err := character.Load(character.Source{Name: "serie", FS: fsys})
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

type testEnv struct {
	*Server
	cat   *character.Catalog
	store *memStore
	logs  *bytes.Buffer
}

// newTestServer construye un servidor con token, almacén en memoria y registro
// capturado. opts permite cambiar la configuración antes de construirlo.
func newTestServer(t *testing.T, opts ...func(*Config)) *testEnv {
	t.Helper()
	logs := &bytes.Buffer{}
	env := &testEnv{cat: testCatalog(t, "chiquito", "eugenio", "klingon"), store: &memStore{}, logs: logs}
	cfg := Config{
		Catalog: env.cat,
		Store:   env.store,
		Token:   testToken,
		Logger:  slog.New(slog.NewTextHandler(logs, nil)),
	}
	for _, o := range opts {
		o(&cfg)
	}
	srv, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	env.Server = srv
	return env
}

// request describe una petición de prueba.
type request struct {
	method, path, body string
	header             map[string]string
	bodyReader         io.Reader
}

func (e *testEnv) do(req request) *httptest.ResponseRecorder {
	var body io.Reader = strings.NewReader(req.body)
	if req.bodyReader != nil {
		body = req.bodyReader
	}
	r := httptest.NewRequest(req.method, req.path, body)
	for k, v := range req.header {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, r)
	return rec
}

func (e *testEnv) get(path string) *httptest.ResponseRecorder {
	return e.do(request{method: "GET", path: path})
}

// postJSON envía un POST JSON, con token si withToken.
func (e *testEnv) postJSON(path, body string, withToken bool) *httptest.ResponseRecorder {
	h := map[string]string{"Content-Type": "application/json"}
	if withToken {
		h["Authorization"] = "Bearer " + testToken
	}
	return e.do(request{method: "POST", path: path, body: body, header: h})
}

// errorOf decodifica el cuerpo de un error y comprueba su forma.
func errorOf(t *testing.T, rec *httptest.ResponseRecorder) errorInfo {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != jsonContentType {
		t.Errorf("Content-Type = %q, quería %q", ct, jsonContentType)
	}
	var body errorBody
	dec := json.NewDecoder(rec.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		t.Fatalf("el cuerpo no es un error uniforme: %v (%s)", err, rec.Body.String())
	}
	if body.Error.Code == "" || body.Error.Message == "" {
		t.Errorf("error sin código o mensaje: %+v", body.Error)
	}
	return body.Error
}

// decode decodifica un cuerpo JSON en v.
func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("cuerpo no es JSON: %v\n%s", err, rec.Body.String())
	}
}

// ok es un manejador de prueba que lee el cuerpo y responde su tamaño.
func (e *testEnv) echo(w http.ResponseWriter, r *http.Request) {
	data, ok := e.readBody(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"len": len(data)})
}

// testPackRaw construye un paquete válido cuyo meta.id es exactamente id, sin
// escapar: sirve para probar ids peligrosos que deben rechazarse.
func testPackRaw(id string) string {
	b, _ := json.Marshal(id)
	return `{"schema_version": 1, "meta": {"id": ` + string(b) + `, "name": "N", "description": "d", "default_intensity": 3}}`
}

// testSeriesFS son los archivos de los personajes de serie de testCatalog.
func testSeriesFS(t *testing.T) fstest.MapFS {
	t.Helper()
	fsys := fstest.MapFS{}
	for _, id := range []string{"chiquito", "eugenio", "klingon"} {
		fsys[id+".json"] = &fstest.MapFile{Data: []byte(testPack(id, `"direct_map": {"hola": "jarl"}`))}
	}
	return fsys
}

// httptestGet hace un GET a un servidor concreto.
func httptestGet(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}
