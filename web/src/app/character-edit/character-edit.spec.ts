import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, TestRequest, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { CharacterDetail } from '../services/api.types';
import { CharacterEdit } from './character-edit';

const PKG = '{\n  "schema_version": 1,\n  "meta": {"id": "chiquito"}\n}\n';

const DETAIL: CharacterDetail = {
  id: 'chiquito',
  name: 'Chiquito',
  description: 'd',
  default_intensity: 3,
  tags: [],
  origin: 'modified',
  avatar: '',
  sources: [],
  preserve_case: true,
  blocks: { direct_map: 1, wildcards: 0, regex_rules: 0, injectors: 0 },
};

const errorBody = (code: string, message: string, details?: unknown[]) => ({ error: { code, message, details } });

describe('CharacterEdit', () => {
  let fixture: ComponentFixture<CharacterEdit>;
  let http: HttpTestingController;
  let navigate: ReturnType<typeof vi.spyOn>;
  const el = () => fixture.nativeElement as HTMLElement;
  const textarea = () => el().querySelector('textarea') as HTMLTextAreaElement;
  const button = (text: string) =>
    Array.from(el().querySelectorAll('button')).find((b) => b.textContent?.includes(text)) as HTMLButtonElement | undefined;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    http = TestBed.inject(HttpTestingController);
    navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    fixture = TestBed.createComponent(CharacterEdit);
  });

  afterEach(() => http.verify());

  const pkgReq = () => http.expectOne('/api/characters/chiquito/package');
  const putReq = () => http.expectOne('/api/characters/chiquito');

  async function reply(req: TestRequest, body: object | string | null, status = 200, headers: Record<string, string> = {}) {
    req.flush(body, { status, statusText: 'x', headers });
    await fixture.whenStable();
  }

  async function open(id = 'chiquito') {
    fixture.componentRef.setInput('id', id);
    await fixture.whenStable();
  }

  /** Abre la edición y responde con el paquete y su huella. */
  async function opened(json = PKG, etag = '"v1"') {
    await open();
    await reply(pkgReq(), json, 200, { ETag: etag });
  }

  async function type(text: string) {
    textarea().value = text;
    textarea().dispatchEvent(new Event('input'));
    await fixture.whenStable();
  }

  async function checkOk(text = '{"nuevo": 1}') {
    await type(text);
    button('Comprobar')!.click();
    await fixture.whenStable();
    await reply(http.expectOne('/api/characters/check'), { valid: true });
  }

  describe('abrir la edición', () => {
    it('mientras carga lo dice', async () => {
      await open();
      expect(el().querySelector('[role="status"]')?.textContent).toContain('Cargando');
      pkgReq();
    });

    it('carga el JSON exacto, indica que el id no se puede cambiar y deja «Guardar» desactivado', async () => {
      await opened();
      expect(textarea().value).toBe(PKG);
      expect(el().querySelector('h1')?.textContent).toContain('chiquito');
      expect(el().textContent).toContain('no se puede cambiar');
      expect(button('Guardar cambios')!.disabled).toBe(true);
    });

    it('no ofrece la plantilla, que sustituiría el personaje', async () => {
      await opened();
      expect(button('plantilla')).toBeUndefined();
    });

    it('pide el paquete del id de la ruta, sin token', async () => {
      await open();
      const req = pkgReq();
      expect(req.request.headers.has('Authorization')).toBe(false);
      await reply(req, PKG, 200, { ETag: '"v1"' });
    });
  });

  describe('guardar', () => {
    it('tras comprobar, envía el texto exacto con la huella cargada y va al detalle con «saved»', async () => {
      await opened();
      await checkOk('{\n "meta": {"id": "chiquito"}\n}');
      expect(button('Guardar cambios')!.disabled).toBe(false);
      button('Guardar cambios')!.click();
      await fixture.whenStable();
      const req = putReq();
      expect(req.request.method).toBe('PUT');
      expect(req.request.body).toBe('{\n "meta": {"id": "chiquito"}\n}');
      expect(req.request.headers.get('If-Match')).toBe('"v1"');
      await reply(req, DETAIL, 200, { ETag: '"v2"' });
      expect(navigate).toHaveBeenCalledWith(['/personajes', 'chiquito'], { state: { saved: true } });
    });

    it('sin comprobar no se puede guardar', async () => {
      await opened();
      await type('{"otro": 1}');
      expect(button('Guardar cambios')!.disabled).toBe(true);
      button('Guardar cambios')!.click();
      http.expectNone('/api/characters/chiquito');
    });

    it('editar tras comprobar desactiva «Guardar» hasta una nueva comprobación', async () => {
      await opened();
      await checkOk();
      expect(button('Guardar cambios')!.disabled).toBe(false);
      await type('{"nuevo": 2}');
      expect(button('Guardar cambios')!.disabled).toBe(true);
      expect(el().textContent).toContain('Comprueba el JSON');
    });

    it('cambiar meta.id: se muestra el error con su ruta, el editor conserva el texto y no se da por hecho', async () => {
      await opened();
      await checkOk('{"meta": {"id": "vader"}}');
      button('Guardar cambios')!.click();
      await fixture.whenStable();
      const details = [{ file: 'entrada', path: 'meta.id', message: 'no coincide con el personaje que se modifica ("chiquito")' }];
      await reply(putReq(), errorBody('invalid_character', 'el paquete no es válido', details), 422);
      expect(el().querySelector('.result')?.textContent).toContain('meta.id');
      expect(el().querySelector('.result')?.textContent).toContain('no coincide');
      expect(textarea().value).toBe('{"meta": {"id": "vader"}}');
      expect(navigate).not.toHaveBeenCalled();
    });

    it('un fallo al guardar conserva el texto y permite reintentar', async () => {
      await opened();
      await checkOk();
      button('Guardar cambios')!.click();
      await fixture.whenStable();
      await reply(putReq(), errorBody('unauthorized', 'falta el token'), 401);
      expect(el().querySelector('.failed')?.textContent).toContain('Token de escritura');
      expect(textarea().value).toBe('{"nuevo": 1}');
      expect(button('Guardar cambios')!.disabled).toBe(false);
      expect(navigate).not.toHaveBeenCalled();
    });

    it('un paquete inválido al comprobar muestra todos los errores y no deja guardar', async () => {
      await opened();
      await type('{"mal": true}');
      button('Comprobar')!.click();
      await fixture.whenStable();
      const errors = [{ file: 'entrada', path: 'meta.default_intensity', message: 'debe estar entre 1 y 5' }];
      await reply(http.expectOne('/api/characters/check'), { valid: false, errors });
      expect(el().querySelector('.result')?.textContent).toContain('meta.default_intensity');
      expect(button('Guardar cambios')!.disabled).toBe(true);
    });
  });

  describe('carga', () => {
    it('un personaje inexistente se indica, con un enlace de vuelta al listado', async () => {
      await open('nada');
      await reply(http.expectOne('/api/characters/nada/package'), errorBody('not_found', 'no existe'), 404);
      expect(el().textContent).toContain('Personaje no encontrado');
      expect(el().textContent).toContain('nada');
      const back = Array.from(el().querySelectorAll('a')).find((a) => a.textContent?.includes('Volver al listado'));
      expect(back?.getAttribute('href')).toBe('/personajes');
      expect(el().querySelector('textarea')).toBeNull();
    });

    it('un error de red se muestra con una acción de reintentar', async () => {
      await open();
      pkgReq().error(new ProgressEvent('error'), { status: 0 });
      await fixture.whenStable();
      expect(el().querySelector('[role="alert"]')?.textContent).toContain('No se pudo conectar');
      button('Reintentar')!.click();
      await fixture.whenStable();
      await reply(pkgReq(), PKG, 200, { ETag: '"v1"' });
      expect(textarea().value).toBe(PKG);
      expect(el().querySelector('[role="alert"]')).toBeNull();
    });
  });

  describe('conflicto de edición', () => {
    /** Edita, comprueba, guarda y el servidor responde 412. */
    async function conflicting(text = '{"mio": 1}') {
      await opened();
      await checkOk(text);
      button('Guardar cambios')!.click();
      await fixture.whenStable();
      await reply(putReq(), errorBody('precondition_failed', 'ha cambiado'), 412);
    }

    it('un 412 explica el cambio, conserva el texto y ofrece las dos acciones', async () => {
      await conflicting();
      expect(el().querySelector('.conflict')?.textContent).toContain('ha cambiado');
      expect(textarea().value).toBe('{"mio": 1}');
      expect(button('Cargar la versión actual')).toBeDefined();
      expect(button('Guardar de todos modos')).toBeDefined();
      expect(navigate).not.toHaveBeenCalled();
    });

    it('«Cargar la versión actual» pone en el editor la del servidor, con su huella nueva', async () => {
      await conflicting();
      button('Cargar la versión actual')!.click();
      await fixture.whenStable();
      await reply(pkgReq(), '{"del": "servidor"}', 200, { ETag: '"v9"' });
      expect(textarea().value).toBe('{"del": "servidor"}');
      expect(el().querySelector('.conflict')).toBeNull();

      // La huella nueva es la que se envía en el siguiente guardado.
      await checkOk('{"otra": 1}');
      button('Guardar cambios')!.click();
      await fixture.whenStable();
      const req = putReq();
      expect(req.request.headers.get('If-Match')).toBe('"v9"');
      await reply(req, DETAIL, 200, { ETag: '"v10"' });
    });

    it('«Guardar de todos modos» guarda el texto comprobado sin exigir la huella y va al detalle', async () => {
      await conflicting();
      button('Guardar de todos modos')!.click();
      await fixture.whenStable();
      const req = putReq();
      expect(req.request.body).toBe('{"mio": 1}');
      expect(req.request.headers.has('If-Match')).toBe(false);
      await reply(req, DETAIL, 200, { ETag: '"v3"' });
      expect(navigate).toHaveBeenCalledWith(['/personajes', 'chiquito'], { state: { saved: true } });
    });

    it('«Guardar de todos modos» está desactivado si el texto cambió desde la comprobación', async () => {
      await conflicting();
      await type('{"mio": 2}');
      expect(button('Guardar de todos modos')!.disabled).toBe(true);
      expect(el().querySelector('.conflict')?.textContent).toContain('comprueba antes el texto');
    });

    it('si falla la recarga, el texto de la persona no se pierde y se explica el motivo', async () => {
      await conflicting();
      button('Cargar la versión actual')!.click();
      await fixture.whenStable();
      pkgReq().error(new ProgressEvent('error'), { status: 0 });
      await fixture.whenStable();
      expect(textarea().value).toBe('{"mio": 1}');
      expect(el().querySelector('.conflict')).not.toBeNull();
      expect(el().textContent).toContain('No se pudo conectar');
    });

    it('mientras hay un conflicto, «Guardar cambios» no vuelve a enviar con la huella vieja', async () => {
      await conflicting();
      expect(button('Guardar cambios')!.disabled).toBe(true);
    });
  });
});
