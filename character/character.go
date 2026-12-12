// Package character define el formato del paquete JSON de un personaje,
// su validación y el catálogo que los reúne.
//
// Un paquete describe, sin código, cómo imitar el estilo de un personaje o una
// jerga. El motor de transformación consume un [Character] ya validado y no
// necesita volver a comprobar nada.
package character

import (
	"regexp"
)

// SchemaVersion es la única versión del formato que se admite.
const SchemaVersion = 1

// Ámbitos admitidos para una [RegexRule].
const (
	ScopeWord     = "word"
	ScopeSentence = "sentence"
	ScopeText     = "text"
)

// Character es un paquete de personaje ya cargado y validado.
type Character struct {
	SchemaVersion int  `json:"schema_version"`
	Meta          Meta `json:"meta"`
	// DirectMap sustituye palabras o expresiones por una de sus alternativas.
	DirectMap DirectMap `json:"direct_map"`
	// Wildcards agrupa textos intercambiables, referenciables como {categoria}.
	Wildcards  Wildcards   `json:"wildcards"`
	RegexRules []RegexRule `json:"regex_rules"`
	Injectors  Injectors   `json:"injectors"`
}

// Meta son los metadatos del personaje.
type Meta struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	DefaultIntensity int      `json:"default_intensity"`
	Avatar           string   `json:"avatar,omitempty"`
	Tags             []string `json:"tags,omitempty"`
	// Sources cita de dónde sale el contenido del paquete (URLs o notas), para
	// que quien lo revise pueda comprobarlo.
	Sources []string `json:"sources,omitempty"`
	// PreserveCase indica si el motor adapta las mayúsculas de los reemplazos a
	// las del texto original. Nulo significa true; usa [Meta.KeepCase] para leerlo.
	PreserveCase *bool `json:"preserve_case,omitempty"`
}

// KeepCase indica si el motor debe adaptar las mayúsculas de los reemplazos a
// las del texto original. Es true salvo que el paquete diga lo contrario.
func (m Meta) KeepCase() bool {
	return m.PreserveCase == nil || *m.PreserveCase
}

// RegexRule es una regla de transformación por patrón.
type RegexRule struct {
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
	// Replace admite $1 y ${nombre} para los grupos de captura.
	Replace string `json:"replace"`
	// Scope es [ScopeWord], [ScopeSentence] o [ScopeText]. Por defecto, word.
	Scope string `json:"scope"`
	// Probability va de 0 a 1. Por defecto, 1.
	Probability float64 `json:"probability"`
	// MinIntensity va de 1 a 5. Por defecto, 1.
	MinIntensity int `json:"min_intensity"`

	// Regexp es el patrón ya compilado; lo rellena la validación.
	Regexp *regexp.Regexp `json:"-"`

	// replaceSet indica si el JSON traía `replace`, para distinguir la
	// ausencia de una cadena vacía (que es válida: borra lo encontrado).
	replaceSet bool
}

// Injectors son los textos de estilo que se insertan según la intensidad.
type Injectors struct {
	Prefix []string `json:"prefix"`
	Middle []string `json:"middle"`
	Suffix []string `json:"suffix"`
}

// Empty indica si no hay ningún inyector en las tres listas.
func (i Injectors) Empty() bool {
	return len(i.Prefix) == 0 && len(i.Middle) == 0 && len(i.Suffix) == 0
}
