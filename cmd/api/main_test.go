package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const token = "token-de-prueba-0123456789"

func env(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

// syncBuffer es un bytes.Buffer seguro para escribir desde el servidor y leer desde el test.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// server es un servidor en marcha para un test.
type server struct {
	addr   string
	stderr *syncBuffer
	cancel context.CancelFunc
	done   chan int
}

// start arranca el servidor con args y espera a que esté listo.
func start(t *testing.T, getenv func(string) string, args ...string) *server {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	s := &server{stderr: &syncBuffer{}, cancel: cancel, done: make(chan int, 1)}
	ready := make(chan string, 1)
	go func() {
		s.done <- run(ctx, append([]string{"-addr", "127.0.0.1:0"}, args...), getenv, s.stderr, func(a string) { ready <- a })
	}()
	select {
	case s.addr = <-ready:
	case code := <-s.done:
		cancel()
		t.Fatalf("el servidor terminó con código %d: %s", code, s.stderr)
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("el servidor no arrancó")
	}
	t.Cleanup(func() { s.stop(t) })
	return s
}

// stop detiene el servidor y devuelve su código de salida.
func (s *server) stop(t *testing.T) int {
	t.Helper()
	s.cancel()
	select {
	case code := <-s.done:
		s.done <- code // permite llamar a stop más de una vez
		return code
	case <-time.After(15 * time.Second):
		t.Fatal("el servidor no se detuvo")
		return -1
	}
}

func (s *server) do(t *testing.T, method, path, body string, headers map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, "http://"+s.addr+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

func TestDefaults(t *testing.T) {
	cfg, err := parseConfig(nil, env(), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.addr != "127.0.0.1:8080" || cfg.maxCharacters != 200 || cfg.dir != "" || cfg.token != "" {
		t.Errorf("valores por defecto = %+v", cfg)
	}
}

func TestStartsReadOnlyAndOnlyOnLoopbackByDefault(t *testing.T) {
	s := start(t, env())
	host, _, _ := net.SplitHostPort(s.addr)
	if host != "127.0.0.1" {
		t.Errorf("escucha en %s, quería solo 127.0.0.1", host)
	}
	code, body := s.do(t, "GET", "/api/health", "", nil)
	if code != 200 || !strings.Contains(body, `"writes_enabled":false`) || !strings.Contains(body, `"can_create":false`) {
		t.Errorf("salud: %d %s", code, body)
	}
	code, body = s.do(t, "POST", "/api/characters", "{}", map[string]string{"Content-Type": "application/json", "Authorization": "Bearer " + token})
	if code != http.StatusForbidden || !strings.Contains(body, "read_only") {
		t.Errorf("crear sin token configurado: %d %s", code, body)
	}
	if !strings.Contains(s.stderr.String(), "solo lectura") {
		t.Errorf("debería avisar del modo de solo lectura:\n%s", s.stderr)
	}
}

func TestConfigPrecedenceFlagsOverEnv(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	cfg, err := parseConfig([]string{"-addr", "127.0.0.1:9", "-dir", dir, "-max-characters", "7"},
		env("TRANSLATER_ADDR", "0.0.0.0:1", "TRANSLATER_DIR", other, "TRANSLATER_MAX_CHARACTERS", "50"), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.addr != "127.0.0.1:9" || cfg.dir != dir || cfg.maxCharacters != 7 {
		t.Errorf("config = %+v", cfg)
	}

	cfg, err = parseConfig(nil, env("TRANSLATER_ADDR", "127.0.0.1:1234", "TRANSLATER_DIR", other, "TRANSLATER_MAX_CHARACTERS", "50", "TRANSLATER_ADMIN_TOKEN", token), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.addr != "127.0.0.1:1234" || cfg.dir != other || cfg.maxCharacters != 50 || cfg.token != token {
		t.Errorf("config desde el entorno = %+v", cfg)
	}
}

func TestInvalidOptions(t *testing.T) {
	file := filepath.Join(t.TempDir(), "archivo")
	os.WriteFile(file, nil, 0o644)
	tests := []struct {
		name string
		args []string
		env  func(string) string
		want string
	}{
		{"máximo cero", []string{"-max-characters", "0"}, env(), "-max-characters"},
		{"máximo negativo", []string{"-max-characters", "-3"}, env(), "-max-characters"},
		{"máximo en el entorno no numérico", nil, env("TRANSLATER_MAX_CHARACTERS", "muchos"), "TRANSLATER_MAX_CHARACTERS"},
		{"dirección vacía", []string{"-addr", ""}, env(), "-addr"},
		{"carpeta inexistente", []string{"-dir", "/no/existe/seguro"}, env(), "/no/existe/seguro"},
		{"la carpeta es un archivo", []string{"-dir", file}, env(), "no es una carpeta"},
		{"argumentos sueltos", []string{"algo"}, env(), "inesperados"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			code := run(context.Background(), tt.args, tt.env, &stderr, nil)
			if code != exitUsage {
				t.Errorf("código %d, quería %d", code, exitUsage)
			}
			if !strings.Contains(stderr.String(), tt.want) {
				t.Errorf("stderr no contiene %q:\n%s", tt.want, &stderr)
			}
		})
	}
}

func TestUnknownFlagAndHelp(t *testing.T) {
	var stderr bytes.Buffer
	if code := run(context.Background(), []string{"-nada"}, env(), &stderr, nil); code != exitUsage || !strings.Contains(stderr.String(), "-nada") {
		t.Errorf("opción desconocida: código %d\n%s", code, &stderr)
	}
	stderr.Reset()
	if code := run(context.Background(), []string{"-h"}, env(), &stderr, nil); code != exitOK || !strings.Contains(stderr.String(), "TRANSLATER_ADMIN_TOKEN") {
		t.Errorf("-h: código %d\n%s", code, &stderr)
	}
}

func TestShortTokenRefusesToStartWithoutLeakingIt(t *testing.T) {
	var stderr bytes.Buffer
	code := run(context.Background(), []string{"-addr", "127.0.0.1:0"}, env("TRANSLATER_ADMIN_TOKEN", "corto-123"), &stderr, nil)
	if code != exitUsage {
		t.Errorf("código %d, quería %d", code, exitUsage)
	}
	if !strings.Contains(stderr.String(), "16 caracteres") || strings.Contains(stderr.String(), "corto-123") {
		t.Errorf("stderr:\n%s", &stderr)
	}
}

func TestInvalidPackInFolderRefusesToStart(t *testing.T) {
	dir := t.TempDir()
	bad := `{"schema_version": 1, "meta": {"id": "malo", "name": "M", "description": "d", "default_intensity": 9}}`
	os.WriteFile(filepath.Join(dir, "malo.json"), []byte(bad), 0o644)

	var stderr bytes.Buffer
	code := run(context.Background(), []string{"-addr", "127.0.0.1:0", "-dir", dir}, env(), &stderr, nil)
	if code != exitFailure {
		t.Errorf("código %d, quería %d", code, exitFailure)
	}
	for _, want := range []string{"malo.json", "meta.default_intensity"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr no contiene %q:\n%s", want, &stderr)
		}
	}
}

func TestDuplicateIDInsideTheFolderRefusesToStart(t *testing.T) {
	dir := t.TempDir()
	pack := `{"schema_version": 1, "meta": {"id": "vader", "name": "Y", "description": "d", "default_intensity": 1}}`
	os.WriteFile(filepath.Join(dir, "uno.json"), []byte(pack), 0o644)
	os.WriteFile(filepath.Join(dir, "dos.json"), []byte(pack), 0o644)

	// Con plazo: si el servidor arrancara por error, no debe colgar la suite.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var stderr bytes.Buffer
	if code := run(ctx, []string{"-addr", "127.0.0.1:0", "-dir", dir}, env(), &stderr, nil); code != exitFailure {
		t.Errorf("código %d, quería %d", code, exitFailure)
	}
	if !strings.Contains(stderr.String(), "uno.json") || !strings.Contains(stderr.String(), "dos.json") {
		t.Errorf("stderr debe nombrar los dos archivos:\n%s", &stderr)
	}
}

func TestFullFlowAndPersistenceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	getenv := env("TRANSLATER_ADMIN_TOKEN", token)
	pack := `{"schema_version": 1, "meta": {"id": "vader", "name": "Vader", "description": "d", "default_intensity": 1}, "direct_map": {"hola": "jarl"}}`
	auth := map[string]string{"Content-Type": "application/json", "Authorization": "Bearer " + token}

	s := start(t, getenv, "-dir", dir)
	if code, body := s.do(t, "GET", "/api/health", "", nil); code != 200 || !strings.Contains(body, `"can_create":true`) {
		t.Fatalf("salud: %d %s", code, body)
	}
	if code, body := s.do(t, "POST", "/api/characters", pack, auth); code != http.StatusCreated {
		t.Fatalf("crear: %d %s", code, body)
	}
	if code, body := s.do(t, "POST", "/api/translate", `{"character":"vader","text":"hola","intensity":1,"seed":1}`,
		map[string]string{"Content-Type": "application/json"}); code != 200 || !strings.Contains(strings.ToLower(body), "jarl") {
		t.Fatalf("traducir: %d %s", code, body)
	}
	if code := s.stop(t); code != exitOK {
		t.Fatalf("código de salida %d", code)
	}

	// Reiniciar con la misma carpeta: yoda sigue ahí.
	s2 := start(t, getenv, "-dir", dir)
	code, body := s2.do(t, "GET", "/api/characters/vader", "", nil)
	if code != 200 {
		t.Fatalf("tras reiniciar: %d %s", code, body)
	}
	var d struct {
		ID string `json:"id"`
	}
	json.Unmarshal([]byte(body), &d)
	if d.ID != "vader" {
		t.Errorf("detalle = %s", body)
	}
}

func TestStartupAndRequestLogsNeverContainTheToken(t *testing.T) {
	dir := t.TempDir()
	s := start(t, env("TRANSLATER_ADMIN_TOKEN", token), "-dir", dir)
	s.do(t, "POST", "/api/characters/check", `{"secreto":"CUERPO-PRIVADO"}`,
		map[string]string{"Content-Type": "application/json", "Authorization": "Bearer " + token})
	s.stop(t)
	logs := s.stderr.String()
	if !strings.Contains(logs, "servidor listo") || !strings.Contains(logs, "servidor detenido") || !strings.Contains(logs, "request_id=") {
		t.Errorf("faltan líneas de registro:\n%s", logs)
	}
	for _, secret := range []string{token, "CUERPO-PRIVADO"} {
		if strings.Contains(logs, secret) {
			t.Errorf("el registro contiene %q:\n%s", secret, logs)
		}
	}
}

func TestGracefulShutdownExitsCleanly(t *testing.T) {
	s := start(t, env())
	if code := s.stop(t); code != exitOK {
		t.Errorf("código de salida %d, quería 0", code)
	}
	if _, err := http.Get("http://" + s.addr + "/api/health"); err == nil {
		t.Error("el servidor no debería aceptar conexiones tras apagarse")
	}
}

func TestServeLetsInFlightRequestsFinish(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		io.WriteString(w, "terminada")
	})}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- serve(ctx, srv, ln, 5*time.Second) }()

	type result struct {
		body string
		err  error
	}
	res := make(chan result, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			res <- result{err: err}
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		res <- result{body: string(b)}
	}()

	<-started
	cancel() // señal de terminación con una petición en curso
	select {
	case err := <-served:
		t.Fatalf("serve terminó antes de que acabara la petición: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	close(release)

	r := <-res
	if r.err != nil || r.body != "terminada" {
		t.Errorf("la petición en curso debía terminar bien: %q, %v", r.body, r.err)
	}
	if err := <-served; err != nil {
		t.Errorf("serve = %v, quería nil", err)
	}
}

func TestServeGivesUpAfterTheGracePeriod(t *testing.T) {
	started := make(chan struct{})
	block := make(chan struct{})
	defer close(block)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-block
	})}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- serve(ctx, srv, ln, 200*time.Millisecond) }()
	go http.Get("http://" + ln.Addr().String())

	<-started
	cancel()
	select {
	case err := <-served:
		if err == nil || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("serve = %v, quería un error de plazo", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("serve no respetó el plazo de apagado")
	}
}

func TestServerClosesConnectionsThatNeverFinishTheirHeaders(t *testing.T) {
	old := readHeaderTimeout
	readHeaderTimeout = 200 * time.Millisecond
	defer func() { readHeaderTimeout = old }()

	s := start(t, env())
	conn, err := net.Dial("tcp", s.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// Cabeceras a medias: falta la línea en blanco final.
	io.WriteString(conn, "GET /api/health HTTP/1.1\r\nHost: x\r\n")

	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, err = io.ReadAll(conn)
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		t.Fatal("el servidor no cerró la conexión en el tiempo configurado")
	}
}

func TestFolderCopyOfASeriesCharacterReplacesIt(t *testing.T) {
	dir := t.TempDir()
	copyOfChiquito := `{"schema_version": 1, "meta": {"id": "chiquito", "name": "Copia", "description": "d", "default_intensity": 1}, "direct_map": {"hola": "zzzcopia"}}`
	if err := os.WriteFile(filepath.Join(dir, "chiquito.json"), []byte(copyOfChiquito), 0o644); err != nil {
		t.Fatal(err)
	}

	// Antes un id repetido entre la serie y la carpeta impedía arrancar; ahora la carpeta sustituye.
	s := start(t, env(), "-dir", dir)
	code, body := s.do(t, "POST", "/api/translate", `{"character":"chiquito","text":"hola","intensity":1,"seed":1}`,
		map[string]string{"Content-Type": "application/json"})
	if code != 200 || !strings.Contains(body, "zzzcopia") {
		t.Errorf("el servidor debería traducir con la copia de la carpeta: %d %s", code, body)
	}
	if code, body := s.do(t, "GET", "/api/characters/chiquito", "", nil); code != 200 || !strings.Contains(body, `"name":"Copia"`) {
		t.Errorf("detalle: %d %s", code, body)
	}
	if code, body := s.do(t, "GET", "/api/health", "", nil); code != 200 || !strings.Contains(body, `"characters":9`) {
		t.Errorf("la copia no debe contarse dos veces: %d %s", code, body)
	}
}
