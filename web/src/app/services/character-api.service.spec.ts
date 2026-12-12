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
  origin: 'builtin',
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

  describe('traducir', () => {
    const RESULT = { character: 'chiquito', text: 'Pecador pecador…', intensity: 3, seed: 1 };

    it('envía exactamente los valores dados y no lleva token', async () => {
      token.set('secreto-0123456789');
      const out = settle(api.translate({ character: 'chiquito', text: 'Hola amigo', intensity: 3, seed: 1 }));
      const req = http.expectOne('/api/translate');
      expect(req.request.method).toBe('POST');
      expect(req.request.body).toEqual({ character: 'chiquito', text: 'Hola amigo', intensity: 3, seed: 1 });
      expect(req.request.headers.has('Authorization')).toBe(false);
      req.flush(RESULT);
      expect(await out).toEqual({ ok: RESULT });
    });

    it('sin semilla no envía el campo seed, y la semilla 0 sí se envía', async () => {
      let out = settle(api.translate({ character: 'chiquito', text: 'Hola', intensity: 2 }));
      let req = http.expectOne('/api/translate');
      expect('seed' in req.request.body).toBe(false);
      req.flush({ character: 'chiquito', text: 'x', intensity: 2 });
      expect(await out).toEqual({ ok: { character: 'chiquito', text: 'x', intensity: 2 } });

      out = settle(api.translate({ character: 'chiquito', text: 'Hola', seed: 0 }));
      req = http.expectOne('/api/translate');
      expect(req.request.body).toEqual({ character: 'chiquito', text: 'Hola', seed: 0 });
      expect('intensity' in req.request.body).toBe(false);
      req.flush({ character: 'chiquito', text: 'x', intensity: 3, seed: 0 });
      await out;
    });

    it.each([
      [400, 'invalid_intensity', 'la intensidad debe estar entre 1 y 5 (hay 9)', 'Intensidad no válida'],
      [400, 'invalid_text', 'el texto contiene un carácter reservado', 'Texto no válido'],
      [422, 'translation_failed', 'la regla «mayusculas» eliminó texto protegido', 'regla «mayusculas»'],
      [404, 'not_found', 'personaje no encontrado: "nada"', 'nada'],
    ])('un %i %s se mapea a un ApiError con un mensaje claro', async (status, code, message, shown) => {
      const out = settle(api.translate({ character: 'chiquito', text: 'x' }));
      http.expectOne('/api/translate').flush(errorBody(code, message), { status, statusText: 'x' });
      const r = (await out) as { err: ApiError };
      expect(r.err).toMatchObject({ kind: 'http', status, code });
      expect(friendlyMessage(r.err)).toContain(shown);
    });

    it('un error de red es un ApiError de red', async () => {
      const out = settle(api.translate({ character: 'chiquito', text: 'x' }));
      http.expectOne('/api/translate').error(new ProgressEvent('error'), { status: 0 });
      const r = (await out) as { err: ApiError };
      expect(r.err).toMatchObject({ kind: 'network', code: 'network' });
      expect(friendlyMessage(r.err)).toContain('No se pudo conectar');
    });
  });

  describe('paquete', () => {
    it('devuelve el JSON exacto como texto y lee la huella de la cabecera ETag', async () => {
      const raw = '{\n\t"schema_version": 1,\n  "meta": {}\n}\n';
      const out = settle(api.package('yoda'));
      const req = http.expectOne('/api/characters/yoda/package');
      expect(req.request.method).toBe('GET');
      expect(req.request.responseType).toBe('text');
      req.flush(raw, { headers: { ETag: '"9f2b6c01d4a7e385"', 'Content-Type': 'application/json' } });
      expect(await out).toEqual({ ok: { json: raw, etag: '"9f2b6c01d4a7e385"' } });
    });

    it('escapa el id y nunca envía el token', async () => {
      token.set('secreto-0123456789');
      const out = settle(api.package('a/b c'));
      const req = http.expectOne('/api/characters/a%2Fb%20c/package');
      expect(req.request.headers.has('Authorization')).toBe(false);
      req.flush('{}', { headers: { ETag: '"x"' } });
      await out;
    });

    it('sin cabecera ETag la huella queda vacía', async () => {
      const out = settle(api.package('yoda'));
      http.expectOne('/api/characters/yoda/package').flush('{}');
      expect(await out).toEqual({ ok: { json: '{}', etag: '' } });
    });

    it('un personaje inexistente es un 404 not_found', async () => {
      const out = settle(api.package('nada'));
      http.expectOne('/api/characters/nada/package').flush(errorBody('not_found', 'personaje no encontrado: "nada"'), {
        status: 404,
        statusText: 'Not Found',
      });
      expect(((await out) as { err: ApiError }).err).toMatchObject({ status: 404, code: 'not_found' });
    });

    it('un error de red es un ApiError de red', async () => {
      const out = settle(api.package('yoda'));
      http.expectOne('/api/characters/yoda/package').error(new ProgressEvent('error'), { status: 0 });
      expect(((await out) as { err: ApiError }).err).toMatchObject({ kind: 'network', code: 'network' });
    });
  });

  describe('modificar', () => {
    it('envía PUT con el cuerpo exacto, el token y la huella en If-Match, y lee el ETag nuevo', async () => {
      token.set('secreto-0123456789');
      const raw = '{\n  "a":   1\n}';
      const out = settle(api.update('yoda', raw, '"v1"'));
      const req = http.expectOne('/api/characters/yoda');
      expect(req.request.method).toBe('PUT');
      expect(req.request.body).toBe(raw);
      expect(req.request.headers.get('Content-Type')).toBe('application/json');
      expect(req.request.headers.get('Authorization')).toBe('Bearer secreto-0123456789');
      expect(req.request.headers.get('If-Match')).toBe('"v1"');
      req.flush(DETAIL, { headers: { ETag: '"v2"' } });
      expect(await out).toEqual({ ok: { detail: DETAIL, etag: '"v2"' } });
    });

    it('sin huella no envía If-Match: gana la última escritura', async () => {
      const out = settle(api.update('yoda', '{}'));
      const req = http.expectOne('/api/characters/yoda');
      expect(req.request.headers.has('If-Match')).toBe(false);
      req.flush(DETAIL, { headers: { ETag: '"v2"' } });
      await out;
    });

    it('un 412 es un ApiError precondition_failed con mensaje claro', async () => {
      const out = settle(api.update('yoda', '{}', '"viejo"'));
      http.expectOne('/api/characters/yoda').flush(errorBody('precondition_failed', 'ha cambiado'), {
        status: 412,
        statusText: 'Precondition Failed',
      });
      const r = (await out) as { err: ApiError };
      expect(r.err).toMatchObject({ status: 412, code: 'precondition_failed' });
      expect(friendlyMessage(r.err)).toContain('otra persona');
    });

    it('un 422 conserva los errores con su ruta, también meta.id', async () => {
      const details = [{ file: 'entrada', path: 'meta.id', message: 'no coincide con el personaje que se modifica ("yoda")' }];
      const out = settle(api.update('yoda', '{}'));
      http.expectOne('/api/characters/yoda').flush(errorBody('invalid_character', 'el paquete no es válido', details), {
        status: 422,
        statusText: 'Unprocessable Entity',
      });
      expect(((await out) as { err: ApiError }).err).toMatchObject({ status: 422, code: 'invalid_character', details });
    });

    it('un 404 es not_found; sin token, 401; en solo lectura, 403 read_only', async () => {
      const cases: [number, string][] = [
        [404, 'not_found'],
        [401, 'unauthorized'],
        [403, 'read_only'],
      ];
      for (const [status, code] of cases) {
        const out = settle(api.update('yoda', '{}'));
        http.expectOne('/api/characters/yoda').flush(errorBody(code, 'x'), { status, statusText: 'x' });
        expect(((await out) as { err: ApiError }).err).toMatchObject({ status, code });
      }
    });

    it('un error de red no se confunde con un resultado', async () => {
      const out = settle(api.update('yoda', '{}'));
      http.expectOne('/api/characters/yoda').error(new ProgressEvent('error'), { status: 0 });
      const r = await out;
      expect('ok' in r).toBe(false);
      expect((r as { err: ApiError }).err.kind).toBe('network');
    });
  });

  describe('restaurar', () => {
    it('envía DELETE a /override con el token y sin cuerpo', async () => {
      token.set('secreto-0123456789');
      const out = settle(api.restore('chiquito'));
      const req = http.expectOne('/api/characters/chiquito/override');
      expect(req.request.method).toBe('DELETE');
      expect(req.request.headers.get('Authorization')).toBe('Bearer secreto-0123456789');
      expect(req.request.headers.has('If-Match')).toBe(false);
      req.flush(null, { status: 204, statusText: 'No Content' });
      expect('ok' in (await out)).toBe(true);
    });

    it('sin token no envía la cabecera y deja que la API responda 401', async () => {
      const out = settle(api.restore('chiquito'));
      const req = http.expectOne('/api/characters/chiquito/override');
      expect(req.request.headers.has('Authorization')).toBe(false);
      req.flush(errorBody('unauthorized', 'falta el token'), { status: 401, statusText: 'Unauthorized' });
      expect(((await out) as { err: ApiError }).err.code).toBe('unauthorized');
    });

    it('un 409 no_override y un 404 not_found se distinguen', async () => {
      let out = settle(api.restore('yoda'));
      http.expectOne('/api/characters/yoda/override').flush(errorBody('no_override', 'sin copia'), { status: 409, statusText: 'Conflict' });
      let r = (await out) as { err: ApiError };
      expect(r.err).toMatchObject({ status: 409, code: 'no_override' });
      expect(friendlyMessage(r.err)).toContain('no tiene una copia');

      out = settle(api.restore('nada'));
      http.expectOne('/api/characters/nada/override').flush(errorBody('not_found', 'no existe'), { status: 404, statusText: 'Not Found' });
      r = (await out) as { err: ApiError };
      expect(r.err).toMatchObject({ status: 404, code: 'not_found' });
    });

    it('un error de red es un ApiError de red', async () => {
      const out = settle(api.restore('chiquito'));
      http.expectOne('/api/characters/chiquito/override').error(new ProgressEvent('error'), { status: 0 });
      expect(((await out) as { err: ApiError }).err.kind).toBe('network');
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
