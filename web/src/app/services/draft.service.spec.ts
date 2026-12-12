import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, TestRequest, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { CharacterDetail } from './api.types';
import { CharacterApiService } from './character-api.service';
import { DraftService } from './draft.service';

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
  blocks: { direct_map: 0, wildcards: 0, regex_rules: 0, injectors: 0 },
};

const errorBody = (code: string, message: string, details?: unknown[]) => ({ error: { code, message, details } });

describe('DraftService', () => {
  let draft: DraftService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [DraftService, provideHttpClient(), provideHttpClientTesting()] });
    draft = TestBed.inject(DraftService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  const checkReq = (): TestRequest => http.expectOne('/api/characters/check');
  const createReq = (): TestRequest => http.expectOne('/api/characters');

  /** Escribe un texto y lo comprueba con éxito. */
  function checkedValid(text = '{"ok":1}') {
    draft.edit(text);
    draft.check();
    checkReq().flush({ valid: true });
  }

  it('empieza vacío, sin comprobar y sin poder guardar', () => {
    expect(draft.text()).toBe('');
    expect(draft.status()).toEqual({ kind: 'idle' });
    expect(draft.canSave()).toBe(false);
    expect(draft.saved()).toBeNull();
  });

  describe('comprobar', () => {
    it('pasa por «comprobando» y termina en válido', () => {
      draft.edit('{"a":1}');
      draft.check();
      expect(draft.status()).toEqual({ kind: 'checking' });
      expect(draft.canSave()).toBe(false);
      const req = checkReq();
      expect(req.request.body).toBe('{"a":1}');
      req.flush({ valid: true });
      expect(draft.status()).toEqual({ kind: 'valid' });
      expect(draft.canSave()).toBe(true);
    });

    it('un resultado inválido guarda todos los errores y no permite guardar', () => {
      const errors = [
        { file: 'entrada', path: 'meta.id', message: 'a' },
        { file: 'entrada', path: 'regex_rules[0].pattern', message: 'b' },
      ];
      draft.edit('{}');
      draft.check();
      checkReq().flush({ valid: false, errors });
      expect(draft.status()).toEqual({ kind: 'invalid', errors });
      expect(draft.canSave()).toBe(false);
    });

    it('un fallo de red no es ni válido ni inválido', () => {
      draft.edit('{}');
      draft.check();
      checkReq().error(new ProgressEvent('error'), { status: 0 });
      const s = draft.status();
      expect(s.kind).toBe('failed');
      expect(s.kind === 'failed' && s.message).toContain('No se pudo conectar');
      expect(draft.canSave()).toBe(false);
    });

    it('un 401 se explica y no permite guardar', () => {
      draft.edit('{}');
      draft.check();
      checkReq().flush(errorBody('unauthorized', 'x'), { status: 401, statusText: 'Unauthorized' });
      const s = draft.status();
      expect(s.kind === 'failed' && s.message).toContain('Token de escritura');
    });

    it('un 403 de solo lectura se explica sin pedir un token', () => {
      draft.edit('{}');
      draft.check();
      checkReq().flush(errorBody('read_only', 'x'), { status: 403, statusText: 'Forbidden' });
      const s = draft.status();
      expect(s.kind === 'failed' && s.message).toContain('solo lectura');
      expect(s.kind === 'failed' && s.message).not.toContain('Token');
    });

    it('una comprobación nueva cancela la anterior', () => {
      draft.edit('{"a":1}');
      draft.check();
      const first = checkReq();
      draft.check();
      expect(first.cancelled).toBe(true);
      checkReq().flush({ valid: true });
      expect(draft.status()).toEqual({ kind: 'valid' });
    });
  });

  describe('guardar solo tras comprobar', () => {
    it('editar después de comprobar desactiva el guardado', () => {
      checkedValid('{"a":1}');
      expect(draft.canSave()).toBe(true);
      draft.edit('{"a":12}');
      expect(draft.status()).toEqual({ kind: 'idle' });
      expect(draft.canSave()).toBe(false);
    });

    it('deshacer la edición no vuelve a activarlo: hay que comprobar otra vez', () => {
      checkedValid('{"a":1}');
      draft.edit('{"a":12}');
      draft.edit('{"a":1}'); // el mismo texto que se comprobó
      expect(draft.canSave()).toBe(false);
      draft.check();
      checkReq().flush({ valid: true });
      expect(draft.canSave()).toBe(true);
    });

    it('«editar» con el mismo texto no invalida nada', () => {
      checkedValid('{"a":1}');
      draft.edit('{"a":1}');
      expect(draft.canSave()).toBe(true);
    });

    it('una respuesta que llega tras editar se ignora', () => {
      draft.edit('{"a":1}');
      draft.check();
      const req = checkReq();
      draft.edit('{"a":2}');
      req.flush({ valid: true });
      expect(draft.status()).toEqual({ kind: 'idle' });
      expect(draft.canSave()).toBe(false);
    });

    it('un resultado inválido no activa el guardado y save() no envía nada', () => {
      draft.edit('{}');
      draft.check();
      checkReq().flush({ valid: false, errors: [{ file: 'entrada', message: 'x' }] });
      draft.save();
      http.expectNone('/api/characters');
      expect(draft.saving()).toBe(false);
    });

    it('sin comprobar, save() no envía nada', () => {
      draft.edit('{"a":1}');
      draft.save();
      http.expectNone('/api/characters');
    });
  });

  describe('guardar', () => {
    it('un alta correcta publica el personaje creado', () => {
      checkedValid('{"a":1}');
      draft.save();
      expect(draft.saving()).toBe(true);
      expect(draft.canSave()).toBe(false); // no se puede guardar dos veces a la vez
      expect(createReq().request.body).toBe('{"a":1}');
    });

    it('un alta correcta deja el personaje en saved', () => {
      checkedValid('{"a":1}');
      draft.save();
      createReq().flush(DETAIL, { status: 201, statusText: 'Created' });
      expect(draft.saved()).toEqual(DETAIL);
      expect(draft.saving()).toBe(false);
    });

    it('un id repetido se explica, se conserva el texto y se sigue pudiendo reintentar', () => {
      checkedValid('{"a":1}');
      draft.save();
      createReq().flush(errorBody('id_in_use', 'el id ya existe: "yoda"'), { status: 409, statusText: 'Conflict' });
      expect(draft.saveError()).toContain('yoda');
      expect(draft.saved()).toBeNull();
      expect(draft.text()).toBe('{"a":1}');
      expect(draft.canSave()).toBe(true);
    });

    it('si el servidor rechaza el paquete, muestra sus errores y no da el alta por hecha', () => {
      checkedValid('{"a":1}');
      draft.save();
      const details = [{ file: 'entrada', path: 'meta.id', message: 'no cumple el formato' }];
      createReq().flush(errorBody('invalid_character', 'el paquete no es válido', details), { status: 422, statusText: 'Unprocessable Entity' });
      expect(draft.status()).toEqual({ kind: 'invalid', errors: details });
      expect(draft.canSave()).toBe(false);
      expect(draft.saved()).toBeNull();
      expect(draft.text()).toBe('{"a":1}');
    });

    it('un fallo de red al guardar conserva el contenido y permite reintentar', () => {
      checkedValid('{"a":1}');
      draft.save();
      createReq().error(new ProgressEvent('error'), { status: 0 });
      expect(draft.saveError()).toContain('No se pudo conectar');
      expect(draft.text()).toBe('{"a":1}');
      expect(draft.canSave()).toBe(true);

      draft.save();
      createReq().flush(DETAIL, { status: 201, statusText: 'Created' });
      expect(draft.saved()).toEqual(DETAIL);
      expect(draft.saveError()).toBeNull();
    });

    it('un 401 al guardar explica dónde poner el token y conserva el contenido', () => {
      checkedValid('{"a":1}');
      draft.save();
      createReq().flush(errorBody('unauthorized', 'x'), { status: 401, statusText: 'Unauthorized' });
      expect(draft.saveError()).toContain('Token de escritura');
      expect(draft.text()).toBe('{"a":1}');
    });

    it('un 403 de solo lectura al guardar se explica', () => {
      checkedValid('{"a":1}');
      draft.save();
      createReq().flush(errorBody('read_only', 'x'), { status: 403, statusText: 'Forbidden' });
      expect(draft.saveError()).toContain('solo lectura');
    });

    it('editar borra el aviso de error de guardado', () => {
      checkedValid('{"a":1}');
      draft.save();
      createReq().error(new ProgressEvent('error'), { status: 0 });
      expect(draft.saveError()).not.toBeNull();
      draft.edit('{"a":2}');
      expect(draft.saveError()).toBeNull();
    });
  });

  it('al destruirse cancela las peticiones en curso', () => {
    draft.edit('{}');
    draft.check();
    const req = checkReq();
    TestBed.resetTestingModule();
    expect(req.cancelled).toBe(true);
  });

  describe('edición de un personaje existente', () => {
    const PKG = { json: '{\n  "meta": {"id": "yoda"}\n}\n', etag: '"v1"' };
    const putReq = (): TestRequest => http.expectOne('/api/characters/yoda');
    const pkgReq = (): TestRequest => http.expectOne('/api/characters/yoda/package');

    beforeEach(() => {
      draft.configure({
        save: (json, ifMatch) =>
          TestBed.inject(CharacterApiService).update('yoda', json, ifMatch ?? undefined),
        reload: () => TestBed.inject(CharacterApiService).package('yoda'),
      });
      draft.load(PKG);
    });

    it('carga el JSON exacto y la huella, sin poder guardar todavía', () => {
      expect(draft.text()).toBe(PKG.json);
      expect(draft.etag()).toBe('"v1"');
      expect(draft.status()).toEqual({ kind: 'idle' });
      expect(draft.canSave()).toBe(false);
      expect(draft.conflict()).toBe(false);
    });

    it('guarda el texto exacto con la huella cargada y anota la nueva', () => {
      draft.edit('{"nuevo": true}');
      draft.check();
      checkReq().flush({ valid: true });
      draft.save();
      expect(draft.saving()).toBe(true);
      const req = putReq();
      expect(req.request.method).toBe('PUT');
      expect(req.request.body).toBe('{"nuevo": true}');
      expect(req.request.headers.get('If-Match')).toBe('"v1"');
      req.flush(DETAIL, { headers: { ETag: '"v2"' } });
      expect(draft.saving()).toBe(false);
      expect(draft.saved()).toEqual(DETAIL);
      expect(draft.etag()).toBe('"v2"');
      expect(draft.conflict()).toBe(false);
    });

    it('no guarda sin comprobar, y editar tras comprobar vuelve a desactivarlo', () => {
      draft.save();
      http.expectNone('/api/characters/yoda');
      checkedValid('{"a":1}');
      expect(draft.canSave()).toBe(true);
      draft.edit('{"a":2}');
      expect(draft.canSave()).toBe(false);
    });

    it('un error en meta.id se muestra con su ruta y no da el cambio por hecho', () => {
      checkedValid('{"meta":{"id":"vader"}}');
      draft.save();
      const details = [{ file: 'entrada', path: 'meta.id', message: 'no coincide con el personaje que se modifica ("yoda")' }];
      putReq().flush(errorBody('invalid_character', 'el paquete no es válido', details), { status: 422, statusText: 'Unprocessable Entity' });
      expect(draft.status()).toEqual({ kind: 'invalid', errors: details });
      expect(draft.text()).toBe('{"meta":{"id":"vader"}}');
      expect(draft.saved()).toBeNull();
      expect(draft.conflict()).toBe(false);
    });

    describe('conflicto de edición', () => {
      /** Edita, comprueba, guarda y recibe un 412. */
      function conflicting(text = '{"mio": 1}') {
        checkedValid(text);
        draft.save();
        putReq().flush(errorBody('precondition_failed', 'ha cambiado'), { status: 412, statusText: 'Precondition Failed' });
      }

      it('un 412 marca el conflicto y conserva el texto, sin dar nada por guardado', () => {
        conflicting();
        expect(draft.conflict()).toBe(true);
        expect(draft.text()).toBe('{"mio": 1}');
        expect(draft.saved()).toBeNull();
        expect(draft.saving()).toBe(false);
        expect(draft.saveError()).toBeNull();
        expect(draft.etag()).toBe('"v1"');
      });

      it('«Cargar la versión actual» sustituye el texto por el del servidor, con su huella nueva', () => {
        conflicting();
        draft.reloadCurrent();
        expect(draft.reloading()).toBe(true);
        expect(draft.canSave()).toBe(false);
        pkgReq().flush('{"servidor": true}', { headers: { ETag: '"v9"' } });
        expect(draft.reloading()).toBe(false);
        expect(draft.text()).toBe('{"servidor": true}');
        expect(draft.etag()).toBe('"v9"');
        expect(draft.conflict()).toBe(false);
        expect(draft.status()).toEqual({ kind: 'idle' });
      });

      it('si falla la recarga, se conserva el texto y el conflicto, y se explica el motivo', () => {
        conflicting();
        draft.reloadCurrent();
        pkgReq().error(new ProgressEvent('error'), { status: 0 });
        expect(draft.reloading()).toBe(false);
        expect(draft.conflict()).toBe(true);
        expect(draft.text()).toBe('{"mio": 1}');
        expect(draft.saveError()).toContain('No se pudo conectar');
      });

      it('«Guardar de todos modos» envía el texto comprobado sin If-Match', () => {
        conflicting();
        draft.saveAnyway();
        const req = putReq();
        expect(req.request.body).toBe('{"mio": 1}');
        expect(req.request.headers.has('If-Match')).toBe(false);
        req.flush(DETAIL, { headers: { ETag: '"v3"' } });
        expect(draft.saved()).toEqual(DETAIL);
        expect(draft.etag()).toBe('"v3"');
        expect(draft.conflict()).toBe(false);
      });

      it('«Guardar de todos modos» exige que el texto esté comprobado', () => {
        conflicting();
        draft.edit('{"mio": 2}');
        draft.saveAnyway();
        http.expectNone('/api/characters/yoda');
        expect(draft.conflict()).toBe(true);
      });

      it('si «Guardar de todos modos» vuelve a fallar por otro motivo, se muestra y el texto sigue ahí', () => {
        conflicting();
        draft.saveAnyway();
        putReq().flush(errorBody('read_only', 'solo lectura'), { status: 403, statusText: 'Forbidden' });
        expect(draft.saveError()).toContain('solo lectura');
        expect(draft.text()).toBe('{"mio": 1}');
      });
    });
  });

  describe('Añadir no cambia', () => {
    it('sin configurar, guarda con create y sin If-Match ni huella', () => {
      checkedValid('{"nuevo": 1}');
      draft.save();
      const req = createReq();
      expect(req.request.method).toBe('POST');
      expect(req.request.headers.has('If-Match')).toBe(false);
      req.flush(DETAIL, { status: 201, statusText: 'Created' });
      expect(draft.saved()).toEqual(DETAIL);
      expect(draft.etag()).toBeNull();
      expect(draft.conflict()).toBe(false);
    });

    it('un 412 (que Añadir nunca recibe) no se trata como conflicto de edición sin acción de recarga', () => {
      checkedValid('{"nuevo": 1}');
      draft.save();
      createReq().flush(errorBody('id_in_use', 'ya existe'), { status: 409, statusText: 'Conflict' });
      expect(draft.conflict()).toBe(false);
      expect(draft.saveError()).toBeTruthy();
    });
  });
});
