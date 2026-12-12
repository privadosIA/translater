import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Observable, firstValueFrom } from 'rxjs';
import { ApiError, friendlyMessage } from './api-error';
import { CharacterDetail } from './api.types';
import { CharacterApiService } from './character-api.service';
import { WriteTokenService } from './write-token.service';

type Outcome<T> = { ok: T } | { err: ApiError };

/** Espera al resultado de un observable sin dejar rechazos sin atender. */
function settle<T>(obs: Observable<T>): Promise<Outcome<T>> {
  return firstValueFrom(obs).then(
    (ok) => ({ ok }),
    (err: ApiError) => ({ err }),
  );
}

const DETAIL: CharacterDetail = {
  id: 'yoda',
  name: 'Yoda',
  description: 'd',
  default_intensity: 1,
  tags: [],
  avatar: '',
  sources: [],
  preserve_case: true,
  blocks: { direct_map: 1, wildcards: 0, regex_rules: 0, injectors: 0 },
};

const errorBody = (code: string, message: string, details?: unknown[]) => ({ error: { code, message, details } });

describe('CharacterApiService', () => {
  let api: CharacterApiService;
  let http: HttpTestingController;
  let token: WriteTokenService;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    api = TestBed.inject(CharacterApiService);
    http = TestBed.inject(HttpTestingController);
    token = TestBed.inject(WriteTokenService);
  });

  afterEach(() => http.verify());

  describe('lecturas', () => {
    it('lista los personajes quitando el envoltorio', async () => {
      const out = settle(api.list());
      const req = http.expectOne('/api/characters');
      expect(req.request.method).toBe('GET');
      req.flush({ characters: [{ id: 'chiquito', name: 'Chiquito', description: 'd', default_intensity: 3, tags: [] }] });
      expect(await out).toEqual({ ok: [expect.objectContaining({ id: 'chiquito' })] });
    });

    it('pide el detalle escapando el id', async () => {
      const out = settle(api.get('a/b c'));
      http.expectOne('/api/characters/a%2Fb%20c').flush(DETAIL);
      expect(await out).toEqual({ ok: DETAIL });
    });

    it('lee la salud', async () => {
      const out = settle(api.health());
      http.expectOne('/api/health').flush({ status: 'ok', characters: 3, writes_enabled: true, can_create: false });
      expect(await out).toEqual({ ok: expect.objectContaining({ writes_enabled: true, can_create: false }) });
    });

    it('un personaje inexistente es un ApiError 404 not_found', async () => {
      const out = settle(api.get('nada'));
      http.expectOne('/api/characters/nada').flush(errorBody('not_found', 'personaje no encontrado: "nada"'), {
        status: 404,
        statusText: 'Not Found',
      });
      const r = (await out) as { err: ApiError };
      expect(r.err).toBeInstanceOf(ApiError);
      expect(r.err).toMatchObject({ kind: 'http', status: 404, code: 'not_found' });
      expect(r.err.message).toContain('nada');
    });

    it('las lecturas nunca llevan el token, aunque esté puesto', async () => {
      token.set('secreto-0123456789');
      const calls = [settle(api.list()), settle(api.get('x')), settle(api.health())];
      for (const url of ['/api/characters', '/api/characters/x', '/api/health']) {
        const req = http.expectOne(url);
        expect(req.request.headers.has('Authorization')).toBe(false);
        req.flush({ characters: [] });
      }
      await Promise.all(calls);
    });
  });

  describe('comprobar', () => {
    const json = '{ "schema_version": 1 }';

    it('un paquete válido da valid y una lista de errores vacía', async () => {
      const out = settle(api.check(json));
      http.expectOne('/api/characters/check').flush({ valid: true });
      expect(await out).toEqual({ ok: { valid: true, errors: [] } });
    });

    it('un paquete inválido es un resultado, no un fallo, y trae todos los errores', async () => {
      const errors = [
        { file: 'entrada', path: 'meta.default_intensity', message: 'la intensidad debe estar entre 1 y 5 (hay 9)' },
        { file: 'entrada', path: 'regex_rules[0].pattern', message: 'patrón inválido' },
      ];
      const out = settle(api.check(json));
      http.expectOne('/api/characters/check').flush({ valid: false, errors });
      expect(await out).toEqual({ ok: { valid: false, errors } });
    });

    it('envía el cuerpo exacto como JSON, sin volver a serializarlo', async () => {
      const raw = '{\n  "a":   1\n}';
      const out = settle(api.check(raw));
      const req = http.expectOne('/api/characters/check');
      expect(req.request.method).toBe('POST');
      expect(req.request.body).toBe(raw);
      expect(req.request.headers.get('Content-Type')).toBe('application/json');
      req.flush({ valid: true });
      await out;
    });

    it('envía el token como Authorization: Bearer', async () => {
      token.set('secreto-0123456789');
      const out = settle(api.check(json));
      const req = http.expectOne('/api/characters/check');
      expect(req.request.headers.get('Authorization')).toBe('Bearer secreto-0123456789');
      req.flush({ valid: true });
      await out;
    });

    it('sin token no envía la cabecera y deja que la API responda', async () => {
      const out = settle(api.check(json));
      const req = http.expectOne('/api/characters/check');
      expect(req.request.headers.has('Authorization')).toBe(false);
      req.flush(errorBody('unauthorized', 'falta el token o no es correcto'), { status: 401, statusText: 'Unauthorized' });
      const r = (await out) as { err: ApiError };
      expect(r.err).toMatchObject({ status: 401, code: 'unauthorized' });
      expect(friendlyMessage(r.err)).toContain('Token de escritura');
    });

    it('un servidor en solo lectura da 403 read_only con un mensaje claro', async () => {
      const out = settle(api.check(json));
      http.expectOne('/api/characters/check').flush(errorBody('read_only', 'solo lectura'), { status: 403, statusText: 'Forbidden' });
      const r = (await out) as { err: ApiError };
      expect(r.err.code).toBe('read_only');
      expect(friendlyMessage(r.err)).toContain('solo lectura');
      expect(friendlyMessage(r.err)).not.toContain('token');
    });

    it('un error de red no se confunde con un resultado de validación', async () => {
      const out = settle(api.check(json));
      http.expectOne('/api/characters/check').error(new ProgressEvent('error'), { status: 0 });
      const r = await out;
      expect('ok' in r).toBe(false);
      expect((r as { err: ApiError }).err).toMatchObject({ kind: 'network', code: 'network' });
      expect(friendlyMessage((r as { err: ApiError }).err)).toContain('No se pudo conectar');
    });
  });

  describe('crear', () => {
    it('un alta correcta devuelve la ficha y envía el token', async () => {
      token.set('secreto-0123456789');
      const out = settle(api.create('{"x":1}'));
      const req = http.expectOne('/api/characters');
      expect(req.request.method).toBe('POST');
      expect(req.request.headers.get('Authorization')).toBe('Bearer secreto-0123456789');
      expect(req.request.body).toBe('{"x":1}');
      req.flush(DETAIL, { status: 201, statusText: 'Created' });
      expect(await out).toEqual({ ok: DETAIL });
    });

    it('un 422 conserva los errores de validación con su ruta', async () => {
      const details = [{ file: 'entrada', path: 'meta.id', message: 'no cumple el formato' }];
      const out = settle(api.create('{}'));
      http.expectOne('/api/characters').flush(errorBody('invalid_character', 'el paquete no es válido', details), {
        status: 422,
        statusText: 'Unprocessable Entity',
      });
      const r = (await out) as { err: ApiError };
      expect(r.err).toMatchObject({ status: 422, code: 'invalid_character', details });
    });

    it('un id repetido es un 409 id_in_use', async () => {
      const out = settle(api.create('{}'));
      http.expectOne('/api/characters').flush(errorBody('id_in_use', 'el id ya existe: "yoda"'), { status: 409, statusText: 'Conflict' });
      const r = (await out) as { err: ApiError };
      expect(r.err).toMatchObject({ status: 409, code: 'id_in_use' });
      expect(friendlyMessage(r.err)).toContain('yoda');
    });

    it('un servidor sin carpeta de personajes da 403 no_storage', async () => {
      const out = settle(api.create('{}'));
      http.expectOne('/api/characters').flush(errorBody('no_storage', 'sin carpeta'), { status: 403, statusText: 'Forbidden' });
      const r = (await out) as { err: ApiError };
      expect(friendlyMessage(r.err)).toContain('carpeta de personajes');
    });

    it('un fallo de red al guardar es un ApiError de red', async () => {
      const out = settle(api.create('{}'));
      http.expectOne('/api/characters').error(new ProgressEvent('error'), { status: 0 });
      expect(((await out) as { err: ApiError }).err.kind).toBe('network');
    });
  });

  describe('respuestas inesperadas', () => {
    it('un error que no es JSON se resume sin mostrar su contenido', async () => {
      const out = settle(api.list());
      http.expectOne('/api/characters').flush('<html>boom</html>', { status: 502, statusText: 'Bad Gateway' });
      const r = (await out) as { err: ApiError };
      expect(r.err).toMatchObject({ kind: 'http', status: 502, code: 'unknown' });
      expect(r.err.message).toContain('502');
      expect(r.err.message).not.toContain('boom');
    });

    it('un 500 interno conserva el mensaje genérico de la API', async () => {
      const out = settle(api.create('{}'));
      http.expectOne('/api/characters').flush(errorBody('internal', 'error interno del servidor'), {
        status: 500,
        statusText: 'Internal Server Error',
      });
      expect(((await out) as { err: ApiError }).err).toMatchObject({ status: 500, code: 'internal' });
    });
  });
});

describe('WriteTokenService', () => {
  let token: WriteTokenService;
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    token = TestBed.inject(WriteTokenService);
  });

  it('empieza vacío y recorta los espacios', () => {
    expect(token.token()).toBe('');
    expect(token.hasToken()).toBe(false);
    token.set('  abc  ');
    expect(token.token()).toBe('abc');
    expect(token.hasToken()).toBe(true);
    token.clear();
    expect(token.hasToken()).toBe(false);
  });

  it('no escribe nada en el almacenamiento del navegador', () => {
    token.set('secreto-0123456789');
    expect(localStorage.length).toBe(0);
    expect(sessionStorage.length).toBe(0);
    expect(document.cookie).not.toContain('secreto');
  });
});
