// Package translater reúne los recursos del traductor que viajan dentro del
// binario, como los paquetes de personaje de serie.
package translater

import (
	"embed"
	"io/fs"
)

//go:embed characters/*.json
var charactersFS embed.FS

// Characters devuelve los paquetes de personaje incluidos de serie, con los
// archivos *.json en la raíz del sistema de archivos devuelto. Está pensado
// para pasarse a [character.Load].
//
// [character.Load]: https://pkg.go.dev/github.com/privadosIA/translater/character#Load
func Characters() fs.FS {
	sub, err := fs.Sub(charactersFS, "characters")
	if err != nil {
		// Solo falla con un nombre de ruta inválido, y este es una constante.
		panic("translater: " + err.Error())
	}
	return sub
}
