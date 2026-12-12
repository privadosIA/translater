package api

import (
	"io/fs"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

func readSwaggerFile(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(swaggerUI, "swaggerui/"+name)
	if err != nil {
		t.Fatalf("falta swaggerui/%s: %v", name, err)
	}
	return string(data)
}

// --- 2.1 Ficheros ----------------------------------------------------------------------

func TestSwaggerUIShipsItsLicenseAndNotice(t *testing.T) {
	if lic := readSwaggerFile(t, "LICENSE"); !strings.Contains(lic, "Apache License") || !strings.Contains(lic, "Version 2.0") {
		t.Error("LICENSE debe ser el texto de la licencia Apache 2.0")
	}
	notice := readSwaggerFile(t, "NOTICE")
	if !regexp.MustCompile(`swagger-ui-dist \d+\.\d+\.\d+`).MatchString(notice) {
		t.Errorf("NOTICE debe nombrar el paquete y su versión:\n%s", notice)
	}
	if !strings.Contains(notice, "Apache-2.0") {
		t.Error("NOTICE debe indicar la licencia")
	}
	readSwaggerFile(t, "swagger-ui-bundle.js.LICENSE.txt")
}

func TestSwaggerUIFilesArePresent(t *testing.T) {
	if n := len(readSwaggerFile(t, "swagger-ui-bundle.js")); n < 1_000_000 {
		t.Errorf("swagger-ui-bundle.js mide %d bytes: no parece el bundle", n)
	}
	if !strings.Contains(readSwaggerFile(t, "swagger-ui.css"), ".swagger-ui") {
		t.Error("swagger-ui.css no parece la hoja de estilos de Swagger UI")
	}
}

// externalRef reconoce una dirección que apunta a otro servidor: con esquema
// http(s) o relativa al protocolo («//host»).
var externalRef = regexp.MustCompile(`(?i)(https?:)?//[a-z0-9][a-z0-9.-]*\.[a-z]{2,}|https?://`)

func TestDocsPageLoadsNothingExternal(t *testing.T) {
	for _, name := range []string{"index.html", "init.js"} {
		content := readSwaggerFile(t, name)
		// Los comentarios no cargan nada: se quitan antes de buscar.
		content = regexp.MustCompile(`(?s)<!--.*?-->|/\*.*?\*/|(?m)//[^\n]*$`).ReplaceAllString(content, "")
		if m := externalRef.FindString(content); m != "" {
			t.Errorf("%s carga o menciona una dirección externa: %q", name, m)
		}
	}
}

func TestDocsPageHasNoInlineScripts(t *testing.T) {
	html := readSwaggerFile(t, "index.html")
	for _, m := range regexp.MustCompile(`(?is)<script\b[^>]*>`).FindAllString(html, -1) {
		if !strings.Contains(m, "src=") {
			t.Errorf("script en línea: %s", m)
		}
	}
	for _, m := range regexp.MustCompile(`(?is)<script\b[^>]*>(.*?)</script>`).FindAllStringSubmatch(html, -1) {
		if strings.TrimSpace(m[1]) != "" {
			t.Errorf("un script con src no debe llevar código en línea: %q", m[1])
		}
	}
	if regexp.MustCompile(`(?i)\son[a-z]+\s*=|javascript:`).MatchString(html) {
		t.Error("la página no debe llevar manejadores de eventos en línea ni javascript:")
	}
}

func TestDocsInitDisablesTheOnlineValidator(t *testing.T) {
	// Sin validatorUrl: null, Swagger UI pide validator.swagger.io desde el navegador.
	init := readSwaggerFile(t, "init.js")
	if !regexp.MustCompile(`validatorUrl:\s*null`).MatchString(init) {
		t.Error("init.js debe poner validatorUrl: null")
	}
	if !strings.Contains(init, "'/api/openapi.json'") {
		t.Error("init.js debe cargar el contrato del propio servidor")
	}
	if regexp.MustCompile(`persistAuthorization:\s*true`).MatchString(init) {
		t.Error("el token no debe persistir entre sesiones")
	}
}

// --- 2.2 Rutas -----------------------------------------------------------------------------

func TestDocsPage(t *testing.T) {
	for _, token := range []string{"", testToken} {
		env := newTestServer(t, func(c *Config) { c.Token = token })
		rec := env.get("/api/docs")
		if rec.Code != http.StatusOK {
			t.Fatalf("token %q: código %d", token, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("Content-Type = %q", ct)
		}
		body := rec.Body.String()
		for _, want := range []string{`id="swagger-ui"`, "/api/docs/swagger-ui-bundle.js", "/api/docs/init.js", "/api/docs/swagger-ui.css"} {
			if !strings.Contains(body, want) {
				t.Errorf("la página no contiene %q", want)
			}
		}
	}
}

func TestDocsTrailingSlashRedirects(t *testing.T) {
	env := newTestServer(t)
	rec := env.get("/api/docs/")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/api/docs" {
		t.Errorf("código %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestDocsFilesHaveTheRightContentType(t *testing.T) {
	env := newTestServer(t)
	tests := []struct{ file, contentType string }{
		{"swagger-ui-bundle.js", "text/javascript; charset=utf-8"},
		{"init.js", "text/javascript; charset=utf-8"},
		{"swagger-ui.css", "text/css; charset=utf-8"},
		{"LICENSE", "text/plain; charset=utf-8"},
		{"NOTICE", "text/plain; charset=utf-8"},
		{"swagger-ui-bundle.js.LICENSE.txt", "text/plain; charset=utf-8"},
	}
	for _, tt := range tests {
		rec := env.get("/api/docs/" + tt.file)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: código %d", tt.file, rec.Code)
			continue
		}
		if ct := rec.Header().Get("Content-Type"); ct != tt.contentType {
			t.Errorf("%s: Content-Type = %q, quería %q", tt.file, ct, tt.contentType)
		}
		if rec.Body.String() != readSwaggerFile(t, tt.file) {
			t.Errorf("%s: el cuerpo no es el fichero incluido", tt.file)
		}
	}
}

func TestDocsUnknownAndUnsafeFiles(t *testing.T) {
	env := newTestServer(t)
	for _, path := range []string{
		"/api/docs/no-existe.js",
		"/api/docs/index.html",
		"/api/docs/..%2Fdocs.go",
		"/api/docs/..%2F..%2Fgo.mod",
		"/api/docs/%2e%2e",
		"/api/docs/.hidden",
		"/api/docs/a%2Fb",
	} {
		rec := env.get(path)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusBadRequest && rec.Code != http.StatusMovedPermanently {
			t.Errorf("%s: código %d, quería un rechazo", path, rec.Code)
		}
		if rec.Code == http.StatusNotFound {
			if e := errorOf(t, rec); e.Code != "not_found" {
				t.Errorf("%s: código de error %q", path, e.Code)
			}
		}
		if strings.Contains(rec.Body.String(), "package api") || strings.Contains(rec.Body.String(), "module ") {
			t.Errorf("%s: revela un fichero del proyecto", path)
		}
	}
}

func TestDocsOnlyAllowGET(t *testing.T) {
	env := newTestServer(t)
	for _, path := range []string{"/api/docs", "/api/docs/init.js"} {
		rec := env.do(request{method: "POST", path: path, body: "{}", header: map[string]string{"Content-Type": "application/json"}})
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET" {
			t.Errorf("%s: código %d, Allow %q", path, rec.Code, rec.Header().Get("Allow"))
		}
		if rec.Header().Get("Content-Security-Policy") != "" {
			t.Errorf("%s: un error en JSON no debe llevar la política de la página", path)
		}
	}
}

// --- Política de seguridad ----------------------------------------------------------------------

func TestDocsResponsesCarryTheContentSecurityPolicy(t *testing.T) {
	env := newTestServer(t)
	for _, path := range []string{"/api/docs", "/api/docs/init.js", "/api/docs/swagger-ui.css", "/api/docs/swagger-ui-bundle.js", "/api/docs/LICENSE"} {
		csp := env.get(path).Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "default-src 'self'") {
			t.Errorf("%s: CSP = %q, debe empezar por default-src 'self'", path, csp)
		}
		if strings.Contains(csp, "script-src") && strings.Contains(csp, "unsafe-inline") {
			t.Errorf("%s: no se deben permitir scripts en línea", path)
		}
		// 'unsafe-inline' solo está permitido en los estilos.
		for _, directive := range strings.Split(csp, ";") {
			directive = strings.TrimSpace(directive)
			if strings.Contains(directive, "unsafe-inline") && !strings.HasPrefix(directive, "style-src") {
				t.Errorf("%s: 'unsafe-inline' fuera de style-src: %q", path, directive)
			}
		}
		for _, bad := range []string{"unsafe-eval", "http:", "https:", "*"} {
			if strings.Contains(strings.ReplaceAll(csp, "'self'", ""), bad) {
				t.Errorf("%s: la política permite %q: %s", path, bad, csp)
			}
		}
		if !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: falta frame-ancestors 'none'", path)
		}
	}
}

func TestOtherResponsesDoNotCarryThePageCSP(t *testing.T) {
	env := newTestServer(t)
	for _, path := range []string{"/api/health", "/api/characters", "/api/characters/chiquito", "/api/openapi.json", "/api/no-existe", "/api/characters/nada"} {
		rec := env.get(path)
		if csp := rec.Header().Get("Content-Security-Policy"); csp != "" {
			t.Errorf("%s: no debería llevar Content-Security-Policy, lleva %q", path, csp)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: pierde nosniff o no-store", path)
		}
	}
	// Los de la documentación los conservan también.
	rec := env.get("/api/docs")
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("la página de documentación pierde nosniff o no-store")
	}
}
