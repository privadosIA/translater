import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { WriteTokenService } from '../services/write-token.service';
import { CharacterCheck } from './character-check';

describe('CharacterCheck', () => {
  let fixture: ComponentFixture<CharacterCheck>;
  let http: HttpTestingController;
  const el = () => fixture.nativeElement as HTMLElement;
  const textarea = () => el().querySelector('textarea') as HTMLTextAreaElement;
  const checkButton = () => el().querySelector('.run button') as HTMLButtonElement;
  const result = () => el().querySelector('.result') as HTMLElement;

  beforeEach(async () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    http = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(CharacterCheck);
    await fixture.whenStable();
  });

  afterEach(() => http.verify());

  async function type(text: string) {
    textarea().value = text;
    textarea().dispatchEvent(new Event('input'));
    await fixture.whenStable();
  }

  async function check(body: object | string, status = 200) {
    checkButton().click();
    await fixture.whenStable();
    http.expectOne('/api/characters/check').flush(body, { status, statusText: 'x' });
    await fixture.whenStable();
  }

  it('explica que no se guarda nada y empieza sin resultado', () => {
    expect(el().querySelector('h1')?.textContent).toBe('Comprobar un JSON');
    expect(el().textContent).toContain('Aquí no se guarda nada');
    expect(result().textContent?.trim()).toBe('');
  });

  describe('JSON válido', () => {
    it('lo indica y no hay nada que guardar', async () => {
      await type('{"schema_version": 1}');
      await check({ valid: true });
      expect(result().querySelector('[role="status"]')?.textContent).toContain('El paquete es válido');
      expect(result().textContent).toContain('No se ha guardado nada');
      expect(el().querySelector('app-error-list')).toBeNull();
      expect(el().textContent).not.toContain('Guardar');
    });

    it('envía el texto exacto del editor', async () => {
      await type('{\n  "schema_version": 1\n}');
      checkButton().click();
      await fixture.whenStable();
      const req = http.expectOne('/api/characters/check');
      expect(req.request.body).toBe('{\n  "schema_version": 1\n}');
      req.flush({ valid: true });
    });
  });

  describe('JSON con errores', () => {
    it('lista todos los errores con su ruta de campo', async () => {
      await type('{}');
      await check({
        valid: false,
        errors: [
          { file: 'entrada', path: 'meta.default_intensity', message: 'la intensidad debe estar entre 1 y 5 (hay 9)' },
          { file: 'entrada', path: 'regex_rules[0].pattern', message: 'patrón inválido' },
        ],
      });
      const items = result().querySelectorAll('li');
      expect(items.length).toBe(2);
      expect(items[0].querySelector('.path')?.textContent).toBe('meta.default_intensity');
      expect(items[1].querySelector('.path')?.textContent).toBe('regex_rules[0].pattern');
      expect(result().querySelector('[role="status"]')).toBeNull();
    });

    it('un JSON mal formado muestra su error de sintaxis y la interfaz sigue siendo utilizable', async () => {
      await type('{"schema_version": 1,');
      await check({ valid: false, errors: [{ file: 'entrada', message: 'JSON mal formado: termina antes de tiempo' }] });
      expect(result().querySelector('li .message')?.textContent).toContain('mal formado');
      expect(result().querySelector('li .path')).toBeNull();

      // Se puede corregir y volver a comprobar.
      await type('{"schema_version": 1}');
      expect(result().textContent?.trim()).toBe('');
      expect(checkButton().disabled).toBe(false);
      await check({ valid: true });
      expect(result().textContent).toContain('El paquete es válido');
    });

    it('editar el texto quita el resultado anterior', async () => {
      await type('{}');
      await check({ valid: false, errors: [{ file: 'entrada', message: 'x' }] });
      expect(result().querySelector('li')).not.toBeNull();
      await type('{"a": 1}');
      expect(result().querySelector('li')).toBeNull();
    });
  });

  describe('el servicio no responde', () => {
    it('informa de que no se pudo comprobar, sin decir que es válido ni inválido', async () => {
      await type('{}');
      checkButton().click();
      await fixture.whenStable();
      http.expectOne('/api/characters/check').error(new ProgressEvent('error'), { status: 0 });
      await fixture.whenStable();
      const alert = result().querySelector('[role="alert"]')!;
      expect(alert.textContent).toContain('No se pudo comprobar');
      expect(alert.textContent).toContain('No se pudo conectar con el servidor');
      expect(result().textContent).not.toContain('es válido');
      expect(result().querySelector('app-error-list')).toBeNull();
    });
  });

  describe('token de escritura', () => {
    it('la petición lleva el token que se haya escrito', async () => {
      TestBed.inject(WriteTokenService).set('secreto-0123456789');
      await type('{}');
      checkButton().click();
      await fixture.whenStable();
      const req = http.expectOne('/api/characters/check');
      expect(req.request.headers.get('Authorization')).toBe('Bearer secreto-0123456789');
      req.flush({ valid: true });
    });

    it('un 401 indica dónde introducir el token y conserva el contenido del editor', async () => {
      await type('{"conservado": true}');
      await check({ error: { code: 'unauthorized', message: 'falta el token' } }, 401);
      expect(result().querySelector('[role="alert"]')?.textContent).toContain('Token de escritura');
      expect(textarea().value).toBe('{"conservado": true}');
    });

    it('un servidor en solo lectura (403) se explica sin pedir un token', async () => {
      await type('{}');
      await check({ error: { code: 'read_only', message: 'solo lectura' } }, 403);
      const text = result().querySelector('[role="alert"]')?.textContent ?? '';
      expect(text).toContain('solo lectura');
      expect(text).not.toContain('Token de escritura');
    });
  });

  describe('mientras comprueba', () => {
    it('desactiva el botón y lo dice, para no enviar dos veces', async () => {
      await type('{}');
      checkButton().click();
      await fixture.whenStable();
      expect(checkButton().disabled).toBe(true);
      expect(checkButton().textContent).toContain('Comprobando');
      http.expectOne('/api/characters/check').flush({ valid: true });
      await fixture.whenStable();
      expect(checkButton().disabled).toBe(false);
      expect(checkButton().textContent).toContain('Comprobar');
    });
  });
});
