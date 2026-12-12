package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
)

// tokenCheck compara tokens en tiempo constante. Guarda solo el resumen del
// token configurado.
type tokenCheck struct {
	digest  [sha256.Size]byte
	enabled bool
}

func newTokenCheck(token string) tokenCheck {
	if token == "" {
		return tokenCheck{}
	}
	return tokenCheck{digest: sha256.Sum256([]byte(token)), enabled: true}
}

// matches compara got con el token configurado sin revelar, por el tiempo que
// tarda, cuántos caracteres coinciden ni la longitud del token: se comparan los
// resúmenes SHA-256, que siempre miden lo mismo.
func (t tokenCheck) matches(got string) bool {
	d := sha256.Sum256([]byte(got))
	return t.enabled && subtle.ConstantTimeCompare(d[:], t.digest[:]) == 1
}

// bearerToken extrae el token de una cabecera «Authorization: Bearer <token>».
func bearerToken(r *http.Request) string {
	scheme, token, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// protect exige el token de escritura. Sin token configurado, el servidor está
// en solo lectura y responde 403 antes de mirar la petición.
func (s *Server) protect(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.token.enabled {
			s.fail(w, http.StatusForbidden, "read_only",
				"el servidor está en modo solo lectura: arráncalo con la variable de entorno TRANSLATER_ADMIN_TOKEN para activar la escritura")
			return
		}
		if !s.token.matches(bearerToken(r)) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			s.fail(w, http.StatusUnauthorized, "unauthorized", "falta el token o no es correcto")
			return
		}
		next(w, r)
	}
}
