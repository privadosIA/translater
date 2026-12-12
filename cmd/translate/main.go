// Command translate traduce un texto al estilo de un personaje desde la terminal.
//
//	translate -character chiquito -intensity 3 -seed 1 "hola amigo"
//	echo "hola amigo" | translate -character klingon
//	translate -list
//	translate -dir ./personajes -character yoda "hola"
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	translater "github.com/privadosIA/translater"
	"github.com/privadosIA/translater/character"
	"github.com/privadosIA/translater/translate"
)

// Códigos de salida.
const (
	exitOK      = 0
	exitFailure = 1 // error al cargar paquetes o al traducir
	exitUsage   = 2 // uso incorrecto
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run es el cuerpo del comando, separado de main para poder probarlo.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("translate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	id := fs.String("character", "", "`id` del personaje")
	intensity := fs.Int("intensity", 0, "intensidad de 1 a 5 (por defecto, la del personaje)")
	seed := fs.Uint64("seed", 0, "semilla para repetir el resultado (por defecto, azar)")
	dir := fs.String("dir", "", "`carpeta` con más paquetes de personaje (*.json)")
	list := fs.Bool("list", false, "lista los personajes y termina")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "uso: translate -character <id> [-intensity N] [-seed N] [-dir carpeta] [texto...]")
		fmt.Fprintln(stderr, "     translate -list [-dir carpeta]")
		fmt.Fprintln(stderr, "Sin texto como argumentos, lo lee de la entrada estándar.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	seedSet := false
	fs.Visit(func(f *flag.Flag) { seedSet = seedSet || f.Name == "seed" })

	if !*list && *id == "" {
		fmt.Fprintln(stderr, "falta -character (o -list)")
		fs.Usage()
		return exitUsage
	}
	if *intensity != 0 && (*intensity < 1 || *intensity > 5) {
		fmt.Fprintf(stderr, "intensidad no válida: debe estar entre 1 y 5 (hay %d)\n", *intensity)
		return exitUsage
	}

	sources := []character.Source{{Name: "embebido", FS: translater.Characters()}}
	if *dir != "" {
		sources = append(sources, character.Source{Name: *dir, FS: os.DirFS(*dir), Replaces: true})
	}
	cat, err := character.Load(sources...)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitFailure
	}

	if *list {
		for _, c := range cat.List() {
			fmt.Fprintf(stdout, "%s\t%s\n", c.Meta.ID, c.Meta.Name)
		}
		return exitOK
	}

	c, ok := cat.Get(*id)
	if !ok {
		fmt.Fprintf(stderr, "personaje no encontrado: %q. Disponibles: %s\n", *id, availableIDs(cat))
		return exitUsage
	}

	text, err := inputText(fs.Args(), stdin)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitFailure
	}

	tr, err := translate.New(c)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitFailure
	}
	opts := translate.Options{Intensity: *intensity}
	if seedSet {
		opts.Seed = seed
	}
	out, err := tr.Translate(text, opts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitFailure
	}
	fmt.Fprintln(stdout, out)
	return exitOK
}

// inputText devuelve el texto a traducir: los argumentos unidos por espacios o,
// si no hay, la entrada estándar sin su salto de línea final.
func inputText(args []string, stdin io.Reader) (string, error) {
	if len(args) > 0 {
		return strings.Join(args, " "), nil
	}
	data, err := io.ReadAll(stdin)
	if err != nil {
		return "", fmt.Errorf("leer la entrada estándar: %w", err)
	}
	text := strings.TrimSuffix(string(data), "\n")
	return strings.TrimSuffix(text, "\r"), nil
}

func availableIDs(cat *character.Catalog) string {
	var ids []string
	for _, c := range cat.List() {
		ids = append(ids, c.Meta.ID)
	}
	return strings.Join(ids, ", ")
}
