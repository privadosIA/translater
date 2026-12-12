package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
)

// readBody lee el cuerpo de una petición JSON. Si no se puede, ya ha respondido
// con el error (415 si el tipo de contenido no es JSON, 413 si supera
// [MaxBodyBytes]) y devuelve false.
func (s *Server) readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		s.fail(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "el Content-Type debe ser application/json")
		return nil, false
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			s.fail(w, http.StatusRequestEntityTooLarge, "body_too_large", "el cuerpo supera 1 MiB")
			return nil, false
		}
		s.fail(w, http.StatusBadRequest, "invalid_request", "no se pudo leer el cuerpo de la petición")
		return nil, false
	}
	return data, true
}
