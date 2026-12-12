package api

import (
	"net/http"
	"strings"
	"testing"
)

// writeRoute registra una ruta de escritura de prueba y devuelve cuántas veces
// se ha ejecutado su manejador.
func writeRoute(env *testEnv) *int {
	calls := 0
	env.handle("/test/escribir", map[string]http.HandlerFunc{"POST": env.protect(func(w http.ResponseWriter, r *http.Request) {
		calls++
		env.echo(w, r)
	})})
	env.handle("/test/leer", map[string]http.HandlerFunc{"GET": func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, "ok") }})
	return &calls
}

func TestWriteWithCorrectToken(t *testing.T) {
	env := newTestServer(t)
	calls := writeRoute(env)
	rec := env.postJSON("/test/escribir", `{}`, true)
	if rec.Code != http.StatusOK || *calls != 1 {
		t.Errorf("código %d, ejecuciones %d", rec.Code, *calls)
	}
}

func TestWriteWithMissingOrWrongToken(t *testing.T) {
	json := "application/json"
	tests := []struct {
		name   string
		header map[string]string
	}{
		{"sin cabecera", map[string]string{"Content-Type": json}},
		{"token distinto", map[string]string{"Content-Type": json, "Authorization": "Bearer otro-token-distinto-123"}},
		{"token con un carácter de más", map[string]string{"Content-Type": json, "Authorization": "Bearer " + testToken + "x"}},
		{"token truncado", map[string]string{"Content-Type": json, "Authorization": "Bearer " + testToken[:len(testToken)-1]}},
		{"otro esquema", map[string]string{"Content-Type": json, "Authorization": "Basic " + testToken}},
		{"sin esquema", map[string]string{"Content-Type": json, "Authorization": testToken}},
		{"esquema sin token", map[string]string{"Content-Type": json, "Authorization": "Bearer"}},
		{"token vacío", map[string]string{"Content-Type": json, "Authorization": "Bearer "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestServer(t)
			calls := writeRoute(env)
			rec := env.do(request{method: "POST", path: "/test/escribir", body: `{}`, header: tt.header})
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("código %d, quería 401", rec.Code)
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("WWW-Authenticate = %q", got)
			}
			if e := errorOf(t, rec); e.Code != "unauthorized" {
				t.Errorf("código de error %q", e.Code)
			}
			if *calls != 0 {
				t.Error("el manejador no debe ejecutarse sin token válido")
			}
			if strings.Contains(env.logs.String(), testToken) {
				t.Error("el registro contiene el token")
			}
		})
	}
}

func TestBearerSchemeIsCaseInsensitive(t *testing.T) {
	env := newTestServer(t)
	writeRoute(env)
	rec := env.do(request{method: "POST", path: "/test/escribir", body: `{}`,
		header: map[string]string{"Content-Type": "application/json", "Authorization": "bearer " + testToken}})
	if rec.Code != http.StatusOK {
		t.Errorf("código %d, quería 200", rec.Code)
	}
}

func TestUnauthorizedDoesNotReadTheBody(t *testing.T) {
	env := newTestServer(t)
	writeRoute(env)
	// Sin token, ni siquiera se comprueba el tipo de contenido ni el tamaño.
	big := &countingReader{remaining: 2 * MaxBodyBytes}
	rec := env.do(request{method: "POST", path: "/test/escribir", bodyReader: big, header: map[string]string{"Content-Type": "text/plain"}})
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("código %d, quería 401", rec.Code)
	}
	if big.read != 0 {
		t.Errorf("se leyeron %d bytes del cuerpo sin autorizar", big.read)
	}
}

func TestReadOnlyServerWithoutToken(t *testing.T) {
	env := newTestServer(t, func(c *Config) { c.Token = "" })
	calls := writeRoute(env)

	for _, h := range []map[string]string{
		{"Content-Type": "application/json"},
		{"Content-Type": "application/json", "Authorization": "Bearer " + testToken},
		{"Content-Type": "application/json", "Authorization": "Bearer "},
	} {
		rec := env.do(request{method: "POST", path: "/test/escribir", body: `{}`, header: h})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("código %d, quería 403", rec.Code)
		}
		e := errorOf(t, rec)
		if e.Code != "read_only" || !strings.Contains(e.Message, "TRANSLATER_ADMIN_TOKEN") {
			t.Errorf("error = %+v, quería read_only con la variable de entorno en el mensaje", e)
		}
		if rec.Header().Get("WWW-Authenticate") != "" {
			t.Error("en solo lectura no hay nada que autenticar")
		}
	}
	if *calls != 0 {
		t.Error("el manejador no debe ejecutarse en solo lectura")
	}
}

func TestReadsNeverNeedToken(t *testing.T) {
	for _, token := range []string{"", testToken} {
		env := newTestServer(t, func(c *Config) { c.Token = token })
		writeRoute(env)
		if rec := env.get("/test/leer"); rec.Code != http.StatusOK {
			t.Errorf("token %q: código %d, quería 200", token, rec.Code)
		}
	}
}

func TestTokenCheckMatches(t *testing.T) {
	check := newTokenCheck("token-secreto-123456")
	tests := map[string]bool{
		"token-secreto-123456":  true,
		"token-secreto-12345":   false,
		"token-secreto-1234567": false,
		"":                      false,
		"TOKEN-SECRETO-123456":  false,
	}
	for got, want := range tests {
		if check.matches(got) != want {
			t.Errorf("matches(%q) = %v, quería %v", got, !want, want)
		}
	}
	if newTokenCheck("").matches("") {
		t.Error("sin token configurado nada debe coincidir, ni la cadena vacía")
	}
}
