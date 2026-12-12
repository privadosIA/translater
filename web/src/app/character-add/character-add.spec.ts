import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, TestRequest, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { CharacterDetail } from '../services/api.types';
import { WriteTokenService } from '../services/write-token.service';
import { MINIMAL_TEMPLATE } from '../shared/json-editor/json-editor';
import { CharacterAdd } from './character-add';

const YODA: CharacterDetail = {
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

describe('CharacterAdd', () => {
  let fixture: ComponentFixture<CharacterAdd>;
  let http: HttpTestingController;
  let navigate: ReturnType<typeof vi.spyOn>;
  const el = () => fixture.nativeElement as HTMLElement;
  const textarea = () => el().querySelector('textarea') as HTMLTextAreaElement;
  const buttons = () => el().querySelectorAll('.run button');
  const checkBtn = () => buttons()[0] as HTMLButtonElement;
  const saveBtn = () => buttons()[1] as HTMLButtonElement;
  const result = () => el().querySelector('.result') as HTMLElement;

  beforeEach(async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    http = TestBed.inject(HttpTestingController);
    navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    fixture = TestBed.createComponent(CharacterAdd);
    await fixture.whenStable();
  });

  afterEach(() => http.verify());

  async function type(text: string) {
    textarea().value = text;
    textarea().dispatchEvent(new Event('input'));
    await fixture.whenStable();
  }

  async function reply(req: TestRequest, body: object | string, status = 200) {
    req.flush(body, { status, statusText: 'x' });
    await fixture.whenStable();
  }

  async function checkOk(text = '{"a":1}') {
    await type(text);
    checkBtn().click();
    await fixture.whenStable();
    await reply(http.expectOne('/api/characters/check'), { valid: true });
  }

  async function save() {
    saveBtn().click();
    await fixture.whenStable();
  }

  it('empieza con «Guardar» desactivado y explica por qué', () => {
    expect(saveBtn().disabled).toBe(true);
    expect(checkBtn().disabled).toBe(false);
    expect(el().querySelector('.hint')?.textContent).toContain('Comprueba el JSON');
  });

  describe('guardar solo tras comprobar', () => {
    it('al comprobar un paquete válido se activa «Guardar»', async () => {
      await checkOk();
      expect(saveBtn().disabled).toBe(false);
      expect(result().querySelector('[role="status"]')?.textContent).toContain('El paquete es válido');
      expect(el().querySelector('.hint')).toBeNull();
    });

    it('editar tras comprobar vuelve a desactivarlo hasta una nueva comprobación correcta', async () => {
      await checkOk('{"a":1}');
      await type('{"a":12}');
      expect(saveBtn().disabled).toBe(true);
      expect(result().querySelector('[role="status"]')).toBeNull();

      checkBtn().click();
      await fixture.whenStable();
      await reply(http.expectOne('/api/characters/check'), { valid: true });
      expect(saveBtn().disabled).toBe(false);
    });

    it('un paquete inválido lista sus errores con la ruta y deja «Guardar» desactivado', async () => {
      await type('{}');
      checkBtn().click();
      await fixture.whenStable();
      await reply(http.expectOne('/api/characters/check'), {
        valid: false,
        errors: [{ file: 'entrada', path: 'meta.id', message: 'no cumple el formato' }],
      });
      expect(result().querySelector('li .path')?.textContent).toBe('meta.id');
      expect(saveBtn().disabled).toBe(true);
    });

    it('con la plantilla de partida se puede comprobar y guardar', async () => {
      (Array.from(el().querySelectorAll('button')).find((b) => b.textContent?.includes('plantilla')) as HTMLButtonElement).click();
      await fixture.whenStable();
      expect(textarea().value).toBe(MINIMAL_TEMPLATE);
      checkBtn().click();
      await fixture.whenStable();
      const req = http.expectOne('/api/characters/check');
      expect(req.request.body).toBe(MINIMAL_TEMPLATE);
      await reply(req, { valid: true });
      expect(saveBtn().disabled).toBe(false);
    });
  });

  describe('alta correcta', () => {
    it('envía el JSON exacto con el token y muestra el detalle del personaje', async () => {
      TestBed.inject(WriteTokenService).set('secreto-0123456789');
      await checkOk('{"id":"yoda"}');
      await save();

      const req = http.expectOne('/api/characters');
      expect(req.request.body).toBe('{"id":"yoda"}');
      expect(req.request.headers.get('Authorization')).toBe('Bearer secreto-0123456789');
      expect(saveBtn().disabled).toBe(true);
      expect(saveBtn().textContent).toContain('Guardando');

      await reply(req, YODA, 201);
      expect(navigate).toHaveBeenCalledWith(['/personajes', 'yoda'], { state: { created: true } });
    });

    it('no se puede enviar dos veces con doble clic', async () => {
      await checkOk();
      saveBtn().click();
      saveBtn().click();
      await fixture.whenStable();
      http.expectOne('/api/characters'); // una sola petición
    });
  });

  describe('fallos al guardar', () => {
    it('un id repetido se explica, se conserva el contenido y se puede reintentar', async () => {
      await checkOk('{"id":"chiquito"}');
      await save();
      await reply(http.expectOne('/api/characters'), { error: { code: 'id_in_use', message: 'el id ya existe: "chiquito"' } }, 409);

      const alert = result().querySelector('[role="alert"]')!;
      expect(alert.textContent).toContain('No se pudo guardar');
      expect(alert.textContent).toContain('chiquito');
      expect(textarea().value).toBe('{"id":"chiquito"}');
      expect(saveBtn().disabled).toBe(false);
      expect(navigate).not.toHaveBeenCalled();
    });

    it('si el servidor rechaza el paquete muestra sus errores y no da el alta por hecha', async () => {
      await checkOk();
      await save();
      await reply(
        http.expectOne('/api/characters'),
        {
          error: {
            code: 'invalid_character',
            message: 'el paquete no es válido',
            details: [{ file: 'entrada', path: 'meta.id', message: 'no cumple el formato' }],
          },
        },
        422,
      );
      expect(result().querySelector('li .path')?.textContent).toBe('meta.id');
      expect(saveBtn().disabled).toBe(true);
      expect(textarea().value).toBe('{"a":1}');
      expect(navigate).not.toHaveBeenCalled();
    });

    it('un fallo de red conserva el contenido y se puede reintentar', async () => {
      await checkOk();
      await save();
      http.expectOne('/api/characters').error(new ProgressEvent('error'), { status: 0 });
      await fixture.whenStable();
      expect(result().querySelector('[role="alert"]')?.textContent).toContain('No se pudo guardar');
      expect(textarea().value).toBe('{"a":1}');
      expect(saveBtn().disabled).toBe(false);

      await save();
      await reply(http.expectOne('/api/characters'), YODA, 201);
      expect(navigate).toHaveBeenCalledTimes(1);
    });

    it('un 401 indica dónde introducir el token', async () => {
      await checkOk();
      await save();
      await reply(http.expectOne('/api/characters'), { error: { code: 'unauthorized', message: 'x' } }, 401);
      expect(result().querySelector('[role="alert"]')?.textContent).toContain('Token de escritura');
      expect(textarea().value).toBe('{"a":1}');
    });

    it('un servidor en solo lectura se explica sin pedir un token', async () => {
      await checkOk();
      await save();
      await reply(http.expectOne('/api/characters'), { error: { code: 'read_only', message: 'x' } }, 403);
      const text = result().querySelector('[role="alert"]')?.textContent ?? '';
      expect(text).toContain('solo lectura');
      expect(text).not.toContain('Token de escritura');
    });

    it('editar quita el aviso de error de guardado', async () => {
      await checkOk();
      await save();
      http.expectOne('/api/characters').error(new ProgressEvent('error'), { status: 0 });
      await fixture.whenStable();
      await type('{"a":2}');
      expect(result().querySelector('[role="alert"]')).toBeNull();
    });
  });

  it('un fallo al comprobar no se confunde con un paquete inválido', async () => {
    await type('{}');
    checkBtn().click();
    await fixture.whenStable();
    http.expectOne('/api/characters/check').error(new ProgressEvent('error'), { status: 0 });
    await fixture.whenStable();
    expect(result().querySelector('[role="alert"]')?.textContent).toContain('No se pudo comprobar');
    expect(result().querySelector('app-error-list')).toBeNull();
    expect(saveBtn().disabled).toBe(true);
  });
});
