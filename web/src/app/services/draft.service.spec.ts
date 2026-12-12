import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, TestRequest, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { CharacterDetail } from './api.types';
import { DraftService } from './draft.service';

const DETAIL: CharacterDetail = {
  id: 'yoda',
  name: 'Yoda',
  description: 'd',
  default_intensity: 1,
  tags: [],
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
});
