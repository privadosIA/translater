package character

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Alternatives son los textos entre los que se elige al sustituir una clave de
// [DirectMap]. En el JSON puede escribirse como un texto o como una lista.
type Alternatives []string

// UnmarshalJSON acepta `"texto"` o `["uno", "dos"]` y normaliza a una lista.
func (a *Alternatives) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte("null")) {
		return nil
	}
	if len(data) > 0 && data[0] == '[' {
		var list []string
		if err := json.Unmarshal(data, &list); err != nil {
			return errors.New("debe ser un texto o una lista de textos")
		}
		*a = list
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err != nil {
		return errors.New("debe ser un texto o una lista de textos")
	}
	*a = Alternatives{single}
	return nil
}

// DirectMap asocia palabras o expresiones con sus alternativas.
type DirectMap map[string]Alternatives

// UnmarshalJSON decodifica el objeto y rechaza claves repetidas exactas, que
// con un mapa normal se perderían en silencio.
func (m *DirectMap) UnmarshalJSON(data []byte) error {
	out, err := decodeUnique[Alternatives](data, "direct_map")
	if err != nil {
		return err
	}
	*m = out
	return nil
}

// Wildcards agrupa por categoría los textos intercambiables.
type Wildcards map[string][]string

// UnmarshalJSON decodifica el objeto y rechaza categorías repetidas exactas.
func (w *Wildcards) UnmarshalJSON(data []byte) error {
	out, err := decodeUnique[[]string](data, "wildcards")
	if err != nil {
		return err
	}
	*w = out
	return nil
}

// decodeUnique decodifica un objeto JSON a un mapa fallando si una clave se
// repite. Las claves que solo difieren en mayúsculas las trata la validación.
func decodeUnique[V any](data []byte, block string) (map[string]V, error) {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, fmt.Errorf("%s debe ser un objeto", block)
	}
	out := make(map[string]V)
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := tok.(string)
		var v V
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("%s[%q]: %w", block, key, err)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("%s: clave duplicada %q", block, key)
		}
		out[key] = v
	}
	return out, nil
}

// UnmarshalJSON aplica los valores por defecto de la regla y rechaza campos
// desconocidos (el decodificador de la regla no hereda esa opción del padre).
func (r *RegexRule) UnmarshalJSON(data []byte) error {
	raw := struct {
		Name         string   `json:"name"`
		Pattern      string   `json:"pattern"`
		Replace      *string  `json:"replace"`
		Scope        *string  `json:"scope"`
		Probability  *float64 `json:"probability"`
		MinIntensity *int     `json:"min_intensity"`
	}{}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return err
	}

	*r = RegexRule{
		Name:         raw.Name,
		Pattern:      raw.Pattern,
		Scope:        ScopeWord,
		Probability:  1,
		MinIntensity: 1,
	}
	if raw.Replace != nil {
		r.Replace, r.replaceSet = *raw.Replace, true
	}
	if raw.Scope != nil {
		r.Scope = *raw.Scope
	}
	if raw.Probability != nil {
		r.Probability = *raw.Probability
	}
	if raw.MinIntensity != nil {
		r.MinIntensity = *raw.MinIntensity
	}
	return nil
}

// decode lee un paquete de forma estricta: un campo desconocido, un JSON mal
// formado o una `schema_version` no soportada son errores. No valida el
// contenido; de eso se encarga [validate].
func decode(file string, data []byte) (*Character, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var c Character
	if err := dec.Decode(&c); err != nil {
		return nil, decodeError(file, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: hay contenido después del objeto JSON", file)
	}
	if c.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("%s: schema_version %d no está soportada (solo se admite la %d)",
			file, c.SchemaVersion, SchemaVersion)
	}
	return &c, nil
}

// decodeError traduce los errores de encoding/json a mensajes que nombran el
// archivo y, cuando se conoce, el campo.
func decodeError(file string, err error) error {
	const unknown = "json: unknown field "
	if msg := err.Error(); strings.HasPrefix(msg, unknown) {
		return fmt.Errorf("%s: campo desconocido %s", file, strings.TrimPrefix(msg, unknown))
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%s: JSON mal formado: termina antes de tiempo", file)
	}
	if errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: el JSON está vacío", file)
	}
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		return fmt.Errorf("%s: JSON mal formado (posición %d): %w", file, syntax.Offset, err)
	}
	var typ *json.UnmarshalTypeError
	if errors.As(err, &typ) && typ.Field != "" {
		return fmt.Errorf("%s: %s: se esperaba %s y hay %s", file, typ.Field, typ.Type, typ.Value)
	}
	return fmt.Errorf("%s: %w", file, err)
}
