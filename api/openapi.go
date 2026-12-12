package api

import (
	_ "embed"
	"net/http"
)

// openAPIDocument es el contrato OpenAPI 3 de la API, escrito a mano. Un test
// comprueba que describe exactamente las rutas del servidor y que las
// respuestas reales tienen la forma que declara.
//
//go:embed openapi.json
var openAPIDocument []byte

// getOpenAPI sirve el contrato. No pide token: describe una API cuyas lecturas
// ya son públicas.
func (s *Server) getOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", jsonContentType)
	w.WriteHeader(http.StatusOK)
	w.Write(openAPIDocument)
}
