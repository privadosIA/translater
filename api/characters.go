package api

import (
	"bytes"
	"errors"
	"net/http"

	"github.com/privadosIA/translater/character"
)

// characterSummary es lo que se lista de cada personaje.
type characterSummary struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	DefaultIntensity int      `json:"default_intensity"`
	Tags             []string `json:"tags"`
}

// blockCounts es el número de elementos de cada bloque de un personaje.
type blockCounts struct {
	DirectMap  int `json:"direct_map"`
	Wildcards  int `json:"wildcards"`
	RegexRules int `json:"regex_rules"`
	// Injectors es la suma de prefix, middle y suffix.
	Injectors int `json:"injectors"`
}

// characterDetail es la ficha completa de un personaje.
type characterDetail struct {
	characterSummary
	Avatar       string      `json:"avatar"`
	Sources      []string    `json:"sources"`
	PreserveCase bool        `json:"preserve_case"`
	Blocks       blockCounts `json:"blocks"`
}

// orEmpty devuelve una lista vacía en lugar de nil, para que salga como [] y no como null.
func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func summaryOf(c *character.Character) characterSummary {
	return characterSummary{
		ID:               c.Meta.ID,
		Name:             c.Meta.Name,
		Description:      c.Meta.Description,
		DefaultIntensity: c.Meta.DefaultIntensity,
		Tags:             orEmpty(c.Meta.Tags),
	}
}

func detailOf(c *character.Character) characterDetail {
	return characterDetail{
		characterSummary: summaryOf(c),
		Avatar:           c.Meta.Avatar,
		Sources:          orEmpty(c.Meta.Sources),
		PreserveCase:     c.Meta.KeepCase(),
		Blocks: blockCounts{
			DirectMap:  len(c.DirectMap),
			Wildcards:  len(c.Wildcards),
			RegexRules: len(c.RegexRules),
			Injectors:  len(c.Injectors.Prefix) + len(c.Injectors.Middle) + len(c.Injectors.Suffix),
		},
	}
}

func (s *Server) registerCharacterRoutes() {
	s.handle("/api/health", map[string]http.HandlerFunc{"GET": s.health})
	s.handle("/api/characters", map[string]http.HandlerFunc{
		"GET":  s.listCharacters,
		"POST": s.protect(s.createCharacter),
	})
	// "check" es una ruta propia (comprobar un JSON), pero también podría ser el
	// id de un personaje: un GET sigue devolviendo su detalle.
	s.handle("/api/characters/check", map[string]http.HandlerFunc{
		"POST": s.protect(s.checkCharacter),
		"GET":  func(w http.ResponseWriter, r *http.Request) { s.detail(w, "check") },
	})
	s.handle("/api/characters/{id}", map[string]http.HandlerFunc{"GET": s.getCharacter})
}

// health informa del estado y de si se puede escribir.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"characters":     s.cat.Len(),
		"writes_enabled": s.token.enabled,
		"can_create":     s.token.enabled && s.store != nil,
	})
}

func (s *Server) listCharacters(w http.ResponseWriter, r *http.Request) {
	list := s.cat.List()
	out := make([]characterSummary, len(list))
	for i, c := range list {
		out[i] = summaryOf(c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"characters": out})
}

func (s *Server) getCharacter(w http.ResponseWriter, r *http.Request) {
	s.detail(w, r.PathValue("id"))
}

// detail responde con la ficha del personaje id, o con un 404.
func (s *Server) detail(w http.ResponseWriter, id string) {
	c, ok := s.cat.Get(id)
	if !ok {
		s.fail(w, http.StatusNotFound, "not_found", "personaje no encontrado: "+quote(id))
		return
	}
	writeJSON(w, http.StatusOK, detailOf(c))
}

// checkResult es la respuesta de comprobar un JSON.
type checkResult struct {
	Valid  bool      `json:"valid"`
	Errors []Problem `json:"errors,omitempty"`
}

// checkCharacter valida un paquete sin guardarlo. Responder que no es válido no
// es un error de la petición, así que siempre es un 200.
func (s *Server) checkCharacter(w http.ResponseWriter, r *http.Request) {
	data, ok := s.readBody(w, r)
	if !ok {
		return
	}
	if len(bytes.TrimSpace(data)) == 0 {
		writeJSON(w, http.StatusOK, checkResult{Errors: []Problem{{File: inputFile, Message: "el cuerpo está vacío"}}})
		return
	}
	if _, err := character.Parse(inputFile, data); err != nil {
		writeJSON(w, http.StatusOK, checkResult{Errors: problemsOf(err)})
		return
	}
	writeJSON(w, http.StatusOK, checkResult{Valid: true})
}

// createCharacter valida un paquete y, si es válido, lo guarda y lo publica.
func (s *Server) createCharacter(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		s.fail(w, http.StatusForbidden, "no_storage",
			"no hay carpeta de personajes configurada: arranca el servidor con la opción -dir para poder crear personajes")
		return
	}
	data, ok := s.readBody(w, r)
	if !ok {
		return
	}

	ch, err := s.cat.Create(data, s.store, s.maxChars)
	var invalid *character.InvalidError
	switch {
	case err == nil:
		w.Header().Set("Location", "/api/characters/"+ch.Meta.ID)
		writeJSON(w, http.StatusCreated, detailOf(ch))
	case errors.As(err, &invalid):
		s.fail(w, http.StatusUnprocessableEntity, "invalid_character", "el paquete no es válido", problemsOf(invalid.Err)...)
	case errors.Is(err, character.ErrIDInUse):
		s.fail(w, http.StatusConflict, "id_in_use", err.Error())
	case errors.Is(err, character.ErrCatalogFull):
		s.fail(w, http.StatusConflict, "catalog_full", err.Error())
	default:
		s.internal(w, r, err)
	}
}
