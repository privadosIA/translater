package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestNotFoundIsJSON(t *testing.T) {
	env := newTestServer(t)
	for _, path := range []string{"/api/nada", "/", "/api/characters/a/b", "/api/characters/"} {
		rec := env.get(path)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: código %d, quería 404", path, rec.Code)
			continue
		}
		if e := errorOf(t, rec); e.Code != "not_found" {
			t.Errorf("%s: código de error %q", path, e.Code)
		}
	}
}

func TestMethodNotAllowedIsJSON(t *testing.T) {
	env := newTestServer(t)
	env.handle("/test/dos", map[string]http.HandlerFunc{
		"GET":  func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, "ok") },
		"POST": env.echo,
	})
	rec := env.do(request{method: "DELETE", path: "/test/dos"})
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("código %d, quería 405", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != "GET, POST" {
		t.Errorf("Allow = %q, quería \"GET, POST\"", got)
	}
	if e := errorOf(t, rec); e.Code != "method_not_allowed" {
		t.Errorf("código de error %q", e.Code)
	}
}

func TestInternalErrorHidesDetails(t *testing.T) {
	env := newTestServer(t)
	env.handle("/test/fallo", map[string]http.HandlerFunc{"GET": func(w http.ResponseWriter, r *http.Request) {
		env.internal(w, r, errors.New("open /var/secreto/personajes/yoda.json: permission denied"))
	}})
	rec := env.get("/test/fallo")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("código %d, quería 500", rec.Code)
	}
	e := errorOf(t, rec)
	if e.Code != "internal" {
		t.Errorf("código de error %q", e.Code)
	}
	if strings.Contains(rec.Body.String(), "secreto") || strings.Contains(rec.Body.String(), "permission") {
		t.Errorf("la respuesta filtra la causa: %s", rec.Body.String())
	}
	// La causa sí queda en el registro, con el identificador para encontrarla.
	id := rec.Header().Get("X-Request-Id")
	if !strings.Contains(env.logs.String(), "permission denied") || !strings.Contains(env.logs.String(), id) {
		t.Errorf("el registro debería tener la causa y el id %s:\n%s", id, env.logs.String())
	}
}

func TestPanicIsRecovered(t *testing.T) {
	env := newTestServer(t)
	env.handle("/test/panico", map[string]http.HandlerFunc{"GET": func(w http.ResponseWriter, r *http.Request) {
		panic("algo muy secreto")
	}})
	rec := env.get("/test/panico")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("código %d, quería 500", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "internal" || strings.Contains(rec.Body.String(), "secreto") {
		t.Errorf("respuesta: %s", rec.Body.String())
	}
	if rec2 := env.get("/api/nada"); rec2.Code != http.StatusNotFound {
		t.Error("el servidor debería seguir funcionando tras un pánico")
	}
}

type countingReader struct {
	remaining int
	read      int
}

func (c *countingReader) Read(p []byte) (int, error) {
	if c.remaining == 0 {
		return 0, io.EOF
	}
	n := len(p)
	if n > c.remaining {
		n = c.remaining
	}
	for i := 0; i < n; i++ {
		p[i] = 'a'
	}
	c.remaining -= n
	c.read += n
	return n, nil
}

func TestBodyLimit(t *testing.T) {
	env := newTestServer(t)
	env.handle("/test/echo", map[string]http.HandlerFunc{"POST": env.echo})
	json := map[string]string{"Content-Type": "application/json"}

	big := &countingReader{remaining: 2 * MaxBodyBytes}
	rec := env.do(request{method: "POST", path: "/test/echo", bodyReader: big, header: json})
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("código %d, quería 413", rec.Code)
	}
	if e := errorOf(t, rec); e.Code != "body_too_large" {
		t.Errorf("código de error %q", e.Code)
	}
	if big.read > MaxBodyBytes+1 {
		t.Errorf("el servidor leyó %d bytes de un cuerpo de %d: no debe leerlo entero", big.read, 2*MaxBodyBytes)
	}

	exact := &countingReader{remaining: MaxBodyBytes}
	if rec := env.do(request{method: "POST", path: "/test/echo", bodyReader: exact, header: json}); rec.Code != http.StatusOK {
		t.Errorf("un cuerpo de exactamente 1 MiB debería aceptarse, código %d", rec.Code)
	}
	over := &countingReader{remaining: MaxBodyBytes + 1}
	if rec := env.do(request{method: "POST", path: "/test/echo", bodyReader: over, header: json}); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("1 MiB más un byte: código %d, quería 413", rec.Code)
	}
}

func TestContentTypeMustBeJSON(t *testing.T) {
	env := newTestServer(t)
	env.handle("/test/echo", map[string]http.HandlerFunc{"POST": env.echo})
	for _, ct := range []string{"text/plain", "", "application/jsonx", "application/x-www-form-urlencoded", "json"} {
		rec := env.do(request{method: "POST", path: "/test/echo", body: "{}", header: map[string]string{"Content-Type": ct}})
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("%q: código %d, quería 415", ct, rec.Code)
			continue
		}
		if e := errorOf(t, rec); e.Code != "unsupported_media_type" {
			t.Errorf("%q: código de error %q", ct, e.Code)
		}
	}
	for _, ct := range []string{"application/json", "application/json; charset=utf-8", "APPLICATION/JSON"} {
		rec := env.do(request{method: "POST", path: "/test/echo", body: "{}", header: map[string]string{"Content-Type": ct}})
		if rec.Code != http.StatusOK {
			t.Errorf("%q: código %d, quería 200", ct, rec.Code)
		}
	}
}

func TestRequestID(t *testing.T) {
	env := newTestServer(t)
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		id := env.get("/api/nada").Header().Get("X-Request-Id")
		if len(id) != 16 || strings.Trim(id, "0123456789abcdef") != "" {
			t.Fatalf("identificador inesperado: %q", id)
		}
		if seen[id] {
			t.Fatalf("identificador repetido: %q", id)
		}
		seen[id] = true
	}

	// El identificador del cliente se ignora: no se puede inyectar texto en el registro.
	env.logs.Reset()
	rec := env.do(request{method: "GET", path: "/api/nada", header: map[string]string{"X-Request-Id": "falso\nlevel=ERROR msg=inyectado"}})
	id := rec.Header().Get("X-Request-Id")
	if strings.Contains(id, "falso") || strings.Contains(env.logs.String(), "inyectado") {
		t.Errorf("se aceptó el identificador del cliente: %q\n%s", id, env.logs.String())
	}
	if !strings.Contains(env.logs.String(), "request_id="+id) {
		t.Errorf("el registro no tiene el identificador %s:\n%s", id, env.logs.String())
	}
}

func TestLogHasNoSensitiveData(t *testing.T) {
	env := newTestServer(t)
	env.handle("/test/echo", map[string]http.HandlerFunc{"POST": env.echo})
	rec := env.do(request{
		method: "POST", path: "/test/echo?q=CONSULTA-SECRETA", body: `{"dato":"CUERPO-SECRETO"}`,
		header: map[string]string{"Content-Type": "application/json", "Authorization": "Bearer " + testToken},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("código %d", rec.Code)
	}
	logs := env.logs.String()
	for _, secret := range []string{"CUERPO-SECRETO", "CONSULTA-SECRETA", testToken, "Authorization", "Bearer"} {
		if strings.Contains(logs, secret) {
			t.Errorf("el registro contiene %q:\n%s", secret, logs)
		}
	}
	for _, want := range []string{"method=POST", "path=/test/echo", "status=200", "duration_ms=", "request_id="} {
		if !strings.Contains(logs, want) {
			t.Errorf("el registro no contiene %q:\n%s", want, logs)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	env := newTestServer(t)
	env.handle("/test/ok", map[string]http.HandlerFunc{"GET": func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, "ok") }})
	for _, path := range []string{"/test/ok", "/api/nada"} {
		h := env.get(path).Header()
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: cabeceras = %v", path, h)
		}
	}
}

func TestNoCORSHeaders(t *testing.T) {
	env := newTestServer(t)
	env.handle("/test/ok", map[string]http.HandlerFunc{"GET": func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, "ok") }})
	origin := map[string]string{"Origin": "http://localhost:4200"}

	for _, req := range []request{
		{method: "GET", path: "/test/ok", header: origin},
		{method: "OPTIONS", path: "/test/ok", header: map[string]string{"Origin": "http://localhost:4200", "Access-Control-Request-Method": "POST"}},
	} {
		rec := env.do(req)
		for name := range rec.Header() {
			if strings.HasPrefix(name, "Access-Control-") {
				t.Errorf("%s %s: cabecera CORS inesperada %s", req.method, req.path, name)
			}
		}
	}
	if rec := env.do(request{method: "OPTIONS", path: "/test/ok"}); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("OPTIONS: código %d, quería 405 en JSON", rec.Code)
	}
}

func TestNewValidatesConfig(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Error("sin catálogo debería fallar")
	}
	_, err := New(Config{Catalog: testCatalog(t, "chiquito"), Token: "corto-123"})
	if err == nil {
		t.Fatal("un token de menos de 16 caracteres debería fallar")
	}
	if strings.Contains(err.Error(), "corto-123") {
		t.Errorf("el error no debe mostrar el token: %v", err)
	}
	if _, err := New(Config{Catalog: testCatalog(t, "chiquito")}); err != nil {
		t.Errorf("sin token es válido (solo lectura): %v", err)
	}
}
