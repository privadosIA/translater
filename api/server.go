// Package api es la API HTTP del traductor: expone el catálogo de personajes y
// el motor de traducción.
//
// Solo usa la biblioteca estándar. El servidor no sabe nada del disco: las
// altas de personajes pasan por el [character.Store] que se le da.
package api

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/privadosIA/translater/character"
)

// MaxBodyBytes es el tamaño máximo del cuerpo de una petición.
const MaxBodyBytes = 1 << 20 // 1 MiB

// MinTokenLength es la longitud mínima del token de escritura.
const MinTokenLength = 16

// Config son los datos con los que se construye un [Server].
type Config struct {
	// Catalog es el catálogo de personajes. Obligatorio.
	Catalog *character.Catalog
	// Store guarda los personajes nuevos. Nil significa que no hay carpeta de
	// personajes configurada y no se pueden crear.
	Store character.Store
	// Token activa la escritura (comprobar y crear). Vacío significa solo lectura.
	Token string
	// MaxCharacters es el máximo de personajes del catálogo (0 = sin límite).
	MaxCharacters int
	// Logger recibe el registro de peticiones. Nil lo descarta.
	Logger *slog.Logger
}

// Route es una ruta registrada y los métodos que admite.
type Route struct {
	Pattern string
	Methods []string
}

// Server es el manejador HTTP de la API.
type Server struct {
	cat      *character.Catalog
	store    character.Store
	maxChars int
	token    tokenCheck
	log      *slog.Logger

	mux     *http.ServeMux
	handler http.Handler
	routes  []Route

	// translators guarda el traductor de cada personaje (un *cachedTranslator), por id.
	translators sync.Map
}

// New construye el servidor. Falla si no hay catálogo o si el token es demasiado corto.
func New(cfg Config) (*Server, error) {
	if cfg.Catalog == nil {
		return nil, errors.New("api: falta el catálogo")
	}
	if cfg.Token != "" && len(cfg.Token) < MinTokenLength {
		return nil, errors.New("api: el token debe tener al menos 16 caracteres")
	}
	log := cfg.Logger
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	s := &Server{
		cat:      cfg.Catalog,
		store:    cfg.Store,
		maxChars: cfg.MaxCharacters,
		token:    newTokenCheck(cfg.Token),
		log:      log,
		mux:      http.NewServeMux(),
	}
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.fail(w, http.StatusNotFound, "not_found", "ruta no encontrada")
	})
	s.registerRoutes()
	s.handler = s.wrap(s.mux)
	return s, nil
}

// ServeHTTP implementa [http.Handler].
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

// Routes devuelve las rutas registradas, ordenadas, para poder comprobar que
// están documentadas.
func (s *Server) Routes() []Route {
	out := make([]Route, len(s.routes))
	copy(out, s.routes)
	sort.Slice(out, func(i, j int) bool { return out[i].Pattern < out[j].Pattern })
	return out
}

// handle registra una ruta y despacha por método a mano: los 404 y 405 de
// ServeMux son texto plano y aquí deben salir en el formato de error uniforme.
func (s *Server) handle(pattern string, methods map[string]http.HandlerFunc) {
	names := make([]string, 0, len(methods))
	for m := range methods {
		names = append(names, m)
	}
	sort.Strings(names)
	allow := strings.Join(names, ", ")

	s.routes = append(s.routes, Route{Pattern: pattern, Methods: names})
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		h, ok := methods[r.Method]
		if !ok {
			w.Header().Set("Allow", allow)
			s.fail(w, http.StatusMethodNotAllowed, "method_not_allowed", "método no permitido; usa "+allow)
			return
		}
		h(w, r)
	})
}

// registerRoutes da de alta las rutas de la API. Cada grupo de rutas vive en su
// propio archivo.
func (s *Server) registerRoutes() {
	s.registerCharacterRoutes()
	s.registerTranslateRoutes()
	s.registerDocsRoutes()
}
