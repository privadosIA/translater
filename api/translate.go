package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/privadosIA/translater/character"
	"github.com/privadosIA/translater/translate"
)

// MaxTextBytes es el tamaño máximo del texto de una traducción. Acota el coste
// de cada petición.
const MaxTextBytes = 50_000

type translateRequest struct {
	Character string  `json:"character"`
	Text      *string `json:"text"`
	Intensity *int    `json:"intensity"`
	Seed      *uint64 `json:"seed"`
}

type translateResponse struct {
	Character string  `json:"character"`
	Text      string  `json:"text"`
	Intensity int     `json:"intensity"`
	Seed      *uint64 `json:"seed,omitempty"`
}

func (s *Server) registerTranslateRoutes() {
	s.handle("/api/translate", map[string]http.HandlerFunc{"POST": s.translate})
}

// cachedTranslator es un traductor junto con el personaje con el que se construyó.
type cachedTranslator struct {
	char *character.Character
	tr   *translate.Translator
}

// translatorFor devuelve el traductor del personaje, construyéndolo la primera
// vez: indexar un personaje cuesta. La caché guarda con cada traductor el
// personaje con el que se construyó y solo lo reutiliza si el catálogo devuelve
// ese mismo objeto. Cada versión de un personaje es un objeto nuevo, así que
// tras modificarlo o restaurarlo se reconstruye sin que nadie tenga que
// invalidar nada, y una traducción concurrente nunca deja un traductor viejo
// como si fuera el actual.
func (s *Server) translatorFor(c *character.Character) (*translate.Translator, error) {
	if v, ok := s.translators.Load(c.Meta.ID); ok {
		if ct := v.(*cachedTranslator); ct.char == c {
			return ct.tr, nil
		}
	}
	t, err := translate.New(c)
	if err != nil {
		return nil, err
	}
	s.translators.Store(c.Meta.ID, &cachedTranslator{char: c, tr: t})
	return t, nil
}

// decodeTranslateRequest lee la petición de traducción. Devuelve un mensaje de
// error legible, o "" si es válida.
func decodeTranslateRequest(data []byte) (translateRequest, string) {
	var req translateRequest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return req, decodeProblem(err)
	}
	if dec.More() {
		return req, "hay contenido después del objeto JSON"
	}
	switch {
	case req.Character == "":
		return req, "falta el campo character"
	case req.Text == nil:
		return req, "falta el campo text"
	}
	return req, ""
}

// decodeProblem traduce un error de encoding/json a un mensaje para el cliente.
func decodeProblem(err error) string {
	if msg := err.Error(); strings.HasPrefix(msg, "json: unknown field ") {
		return "campo desconocido " + strings.TrimPrefix(msg, "json: unknown field ")
	}
	var typ *json.UnmarshalTypeError
	if errors.As(err, &typ) {
		switch typ.Field {
		case "seed":
			return "seed debe ser un entero no negativo"
		case "intensity":
			return "intensity debe ser un entero"
		case "":
			return "el cuerpo debe ser un objeto JSON"
		}
		return fmt.Sprintf("el campo %s tiene un tipo incorrecto (se esperaba %s)", typ.Field, typ.Type)
	}
	if errors.Is(err, io.EOF) {
		return "el cuerpo está vacío"
	}
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "JSON mal formado"
	}
	return "no se pudo leer el cuerpo como JSON"
}

func (s *Server) translate(w http.ResponseWriter, r *http.Request) {
	data, ok := s.readBody(w, r)
	if !ok {
		return
	}
	req, problem := decodeTranslateRequest(data)
	if problem != "" {
		s.fail(w, http.StatusBadRequest, "invalid_request", problem)
		return
	}

	c, ok := s.cat.Get(req.Character)
	if !ok {
		s.fail(w, http.StatusNotFound, "not_found", "personaje no encontrado: "+quote(req.Character))
		return
	}
	intensity := c.Meta.DefaultIntensity
	if req.Intensity != nil {
		intensity = *req.Intensity
		if intensity < 1 || intensity > 5 {
			s.fail(w, http.StatusBadRequest, "invalid_intensity",
				fmt.Sprintf("la intensidad debe estar entre 1 y 5 (hay %d)", intensity))
			return
		}
	}
	if len(*req.Text) > MaxTextBytes {
		s.fail(w, http.StatusBadRequest, "invalid_text", fmt.Sprintf("el texto supera %d bytes", MaxTextBytes))
		return
	}

	tr, err := s.translatorFor(c)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out, err := tr.Translate(*req.Text, translate.Options{Intensity: intensity, Seed: req.Seed})
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, translateResponse{Character: c.Meta.ID, Text: out, Intensity: intensity, Seed: req.Seed})
	case errors.Is(err, translate.ErrIntensity):
		s.fail(w, http.StatusBadRequest, "invalid_intensity", err.Error())
	case errors.Is(err, translate.ErrReservedRune):
		s.fail(w, http.StatusBadRequest, "invalid_text", err.Error())
	case errors.Is(err, translate.ErrRuleDroppedText):
		s.fail(w, http.StatusUnprocessableEntity, "translation_failed", err.Error())
	default:
		s.internal(w, r, err)
	}
}
