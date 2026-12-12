package api

import (
	"encoding/json"
	"net/http"
)

const jsonContentType = "application/json; charset=utf-8"

// Problem es un error de validación localizado en un campo, con la misma forma
// que [character.FieldError].
type Problem struct {
	File    string `json:"file"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

// errorBody es la forma única de toda respuesta de error.
type errorBody struct {
	Error errorInfo `json:"error"`
}

type errorInfo struct {
	Code    string    `json:"code"`
	Message string    `json:"message"`
	Details []Problem `json:"details,omitempty"`
}

// writeJSON escribe v como JSON con el código indicado. Si v no se puede
// codificar, responde un 500 genérico en su lugar.
func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		status = http.StatusInternalServerError
		data, _ = json.Marshal(errorBody{Error: errorInfo{Code: "internal", Message: "error interno del servidor"}})
	}
	w.Header().Set("Content-Type", jsonContentType)
	w.WriteHeader(status)
	w.Write(append(data, '\n'))
}

// fail responde con un error en el formato uniforme.
func (s *Server) fail(w http.ResponseWriter, status int, code, message string, details ...Problem) {
	writeJSON(w, status, errorBody{Error: errorInfo{Code: code, Message: message, Details: details}})
}

// internal registra la causa de un error inesperado y responde un 500 genérico,
// sin rutas del sistema ni trazas. El identificador de petición permite
// encontrar la causa en el registro.
func (s *Server) internal(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("error interno", "request_id", requestID(r.Context()), "error", err)
	s.fail(w, http.StatusInternalServerError, "internal", "error interno del servidor")
}

// quote devuelve s entre comillas y escapado, para mostrar en un mensaje un
// valor que viene del cliente sin que pueda alterar su forma.
func quote(s string) string {
	data, err := json.Marshal(s)
	if err != nil {
		return `"?"`
	}
	return string(data)
}
