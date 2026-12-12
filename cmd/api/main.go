// Command api arranca el servidor HTTP del traductor.
//
//	TRANSLATER_ADMIN_TOKEN=un-token-de-16-o-mas-caracteres api -dir ./personajes
//
// Sin TRANSLATER_ADMIN_TOKEN el servidor es de solo lectura: lista, consulta y
// traduce, pero no deja comprobar ni crear personajes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	translater "github.com/privadosIA/translater"
	"github.com/privadosIA/translater/api"
	"github.com/privadosIA/translater/character"
)

// Códigos de salida.
const (
	exitOK      = 0
	exitFailure = 1 // fallo al cargar personajes o al servir
	exitUsage   = 2 // configuración inválida
)

const (
	defaultAddr          = "127.0.0.1:8080"
	defaultMaxCharacters = 200
	shutdownGrace        = 10 * time.Second
)

// Los timeouts del servidor. Son variables para poder acortarlos en los tests.
var (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 15 * time.Second
	idleTimeout       = 60 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Getenv, os.Stderr, nil))
}

// config es la configuración del servidor.
type config struct {
	addr          string
	dir           string
	maxCharacters int
	token         string
}

// flagError es un error de las opciones que el paquete flag ya ha mostrado.
type flagError struct{ error }

func (e *flagError) Unwrap() error { return e.error }

// parseConfig lee la configuración de las opciones y del entorno. Una opción
// de línea de comandos gana a su variable de entorno, y esta al valor por
// defecto. El token solo se lee del entorno: una opción quedaría a la vista en
// la lista de procesos.
func parseConfig(args []string, getenv func(string) string, stderr io.Writer) (config, error) {
	cfg := config{
		addr:          defaultAddr,
		dir:           getenv("TRANSLATER_DIR"),
		maxCharacters: defaultMaxCharacters,
		token:         getenv("TRANSLATER_ADMIN_TOKEN"),
	}
	if v := getenv("TRANSLATER_ADDR"); v != "" {
		cfg.addr = v
	}
	if v := getenv("TRANSLATER_MAX_CHARACTERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return cfg, fmt.Errorf("TRANSLATER_MAX_CHARACTERS debe ser un número entero (hay %q)", v)
		}
		cfg.maxCharacters = n
	}

	fs := flag.NewFlagSet("api", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&cfg.addr, "addr", cfg.addr, "dirección en la que escucha (o TRANSLATER_ADDR)")
	fs.StringVar(&cfg.dir, "dir", cfg.dir, "carpeta con los personajes creados y los añadidos a mano (o TRANSLATER_DIR)")
	fs.IntVar(&cfg.maxCharacters, "max-characters", cfg.maxCharacters, "máximo de personajes en el catálogo (o TRANSLATER_MAX_CHARACTERS)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "uso: api [-addr dirección] [-dir carpeta] [-max-characters N]")
		fmt.Fprintln(stderr, "El token de escritura se lee de la variable de entorno TRANSLATER_ADMIN_TOKEN (mínimo 16 caracteres).")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return cfg, err
		}
		return cfg, &flagError{err}
	}
	if fs.NArg() > 0 {
		return cfg, fmt.Errorf("argumentos inesperados: %v", fs.Args())
	}

	switch {
	case cfg.addr == "":
		return cfg, errors.New("-addr no puede estar vacío")
	case cfg.maxCharacters <= 0:
		return cfg, fmt.Errorf("-max-characters debe ser mayor que cero (hay %d)", cfg.maxCharacters)
	case cfg.token != "" && len(cfg.token) < api.MinTokenLength:
		// Nunca se muestra el token, ni siquiera para decir qué está mal.
		return cfg, fmt.Errorf("TRANSLATER_ADMIN_TOKEN debe tener al menos %d caracteres", api.MinTokenLength)
	}
	if cfg.dir != "" {
		info, err := os.Stat(cfg.dir)
		switch {
		case err != nil:
			return cfg, fmt.Errorf("-dir: la carpeta de personajes %q no existe o no se puede leer", cfg.dir)
		case !info.IsDir():
			return cfg, fmt.Errorf("-dir: %q no es una carpeta", cfg.dir)
		}
	}
	return cfg, nil
}

// run arranca el servidor y lo mantiene hasta que ctx se cancele. ready, si no
// es nil, recibe la dirección real de escucha cuando el servidor ya acepta
// conexiones (útil con el puerto 0).
func run(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer, ready func(addr string)) int {
	cfg, err := parseConfig(args, getenv, stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		var shown *flagError
		if !errors.As(err, &shown) {
			fmt.Fprintln(stderr, err)
		}
		return exitUsage
	}
	log := slog.New(slog.NewTextHandler(stderr, nil))

	sources := []character.Source{{Name: "embebido", FS: translater.Characters()}}
	var store character.Store
	if cfg.dir != "" {
		sources = append(sources, character.Source{Name: cfg.dir, FS: os.DirFS(cfg.dir), Replaces: true})
		store = character.DirStore{Dir: cfg.dir}
	}
	cat, err := character.Load(sources...)
	if err != nil {
		// Un error por línea, cada uno con su archivo y la ruta del campo.
		fmt.Fprintln(stderr, err)
		return exitFailure
	}

	handler, err := api.New(api.Config{
		Catalog:       cat,
		Store:         store,
		Token:         cfg.token,
		MaxCharacters: cfg.maxCharacters,
		Logger:        log,
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}

	ln, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitFailure
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	log.Info("servidor listo",
		"addr", ln.Addr().String(),
		"characters", cat.Len(),
		"writes_enabled", cfg.token != "",
		"can_create", cfg.token != "" && store != nil,
	)
	if cfg.token == "" {
		log.Warn("sin TRANSLATER_ADMIN_TOKEN: el servidor es de solo lectura")
	}
	if ready != nil {
		ready(ln.Addr().String())
	}

	if err := serve(ctx, srv, ln, shutdownGrace); err != nil {
		log.Error("el servidor terminó con error", "error", err)
		return exitFailure
	}
	log.Info("servidor detenido")
	return exitOK
}

// serve atiende ln hasta que ctx se cancele. Entonces deja de aceptar
// conexiones y espera hasta grace a que terminen las peticiones en curso.
func serve(ctx context.Context, srv *http.Server, ln net.Listener, grace time.Duration) error {
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		srv.Close()
		return fmt.Errorf("apagado ordenado: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
