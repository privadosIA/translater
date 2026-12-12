package api

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// swaggerUI son los ficheros de la página de documentación: una copia de
// swagger-ui-dist (ver api/swaggerui/NOTICE) y los dos ficheros propios
// index.html e init.js. Van dentro del binario: la página funciona sin internet.
//
//go:embed swaggerui
var swaggerUI embed.FS

// docsCSP es la política de seguridad de la página de documentación y de sus
// ficheros: solo el propio origen, sin scripts en línea ni de otros orígenes.
// Swagger UI necesita estilos en línea e imágenes data:.
const docsCSP = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'"

// docsContentTypes da el tipo de contenido de cada fichero por su extensión; el
// JavaScript se sirve como text/javascript.
var docsContentTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".txt":  "text/plain; charset=utf-8",
}

func (s *Server) registerDocsRoutes() {
	s.handle("/api/openapi.json", map[string]http.HandlerFunc{"GET": s.getOpenAPI})
	s.handle("/api/docs", map[string]http.HandlerFunc{"GET": s.docsPage})
	s.handle("/api/docs/{$}", map[string]http.HandlerFunc{"GET": s.docsRedirect})
	s.handle("/api/docs/{file}", map[string]http.HandlerFunc{"GET": s.docsFile})
}

// docsPage sirve la página de Swagger UI.
func (s *Server) docsPage(w http.ResponseWriter, r *http.Request) { s.serveDocsFile(w, "index.html") }

// docsRedirect lleva /api/docs/ a /api/docs.
func (s *Server) docsRedirect(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/api/docs", http.StatusMovedPermanently)
}

// docsFile sirve un fichero de Swagger UI. index.html solo se ve en /api/docs.
func (s *Server) docsFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	// Un solo nombre de fichero, sin rutas: el valor viene del cliente.
	if name == "index.html" || name != path.Base(name) || strings.HasPrefix(name, ".") {
		s.fail(w, http.StatusNotFound, "not_found", "ruta no encontrada")
		return
	}
	s.serveDocsFile(w, name)
}

func (s *Server) serveDocsFile(w http.ResponseWriter, name string) {
	data, err := fs.ReadFile(swaggerUI, path.Join("swaggerui", name))
	if err != nil {
		s.fail(w, http.StatusNotFound, "not_found", "ruta no encontrada")
		return
	}
	ct, ok := docsContentTypes[path.Ext(name)]
	if !ok {
		ct = "text/plain; charset=utf-8" // LICENSE y NOTICE no tienen extensión
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Security-Policy", docsCSP)
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}
