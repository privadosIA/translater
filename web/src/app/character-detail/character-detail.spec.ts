import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { CharacterDetail as Detail } from '../services/api.types';
import { CharacterDetail } from './character-detail';

const detail = (extra: Partial<Detail> = {}): Detail => ({
  id: 'chiquito',
  name: 'Chiquito',
  description: 'Muletillas de Chiquito.',
  default_intensity: 3,
  tags: ['humor', 'españa'],
  origin: 'builtin',
  avatar: '',
  sources: [],
  preserve_case: true,
  blocks: { direct_map: 20, wildcards: 3, regex_rules: 4, injectors: 12 },
  ...extra,
});

describe('CharacterDetail', () => {
  let fixture: ComponentFixture<CharacterDetail>;
  let http: HttpTestingController;
  const el = () => fixture.nativeElement as HTMLElement;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    http = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(CharacterDetail);
  });

  afterEach(() => http.verify());

  async function open(id: string, response?: Detail | { status: number; body: object | string }) {
    fixture.componentRef.setInput('id', id);
    await fixture.whenStable();
    if (response) {
      const req = http.expectOne(`/api/characters/${id}`);
      if ('status' in response) req.flush(response.body, { status: response.status, statusText: 'x' });
      else req.flush(response);
      await fixture.whenStable();
    }
  }

  it('mientras carga lo dice', async () => {
    await open('chiquito');
    expect(el().querySelector('[role="status"]')?.textContent).toContain('Cargando');
    http.expectOne('/api/characters/chiquito');
  });

  describe('con fuentes', () => {
    beforeEach(async () => {
      await open(
        'chiquito',
        detail({
          sources: ['https://github.com/jdvivar/chiquito-ipsum-api', 'Contenido propio de ejemplo', 'javascript:alert(1)'],
        }),
      );
    });

    it('muestra los metadatos del personaje', () => {
      expect(el().querySelector('h1')?.textContent).toBe('Chiquito');
      expect(el().querySelector('.id')?.textContent).toBe('chiquito');
      expect(el().querySelector('.description')?.textContent).toBe('Muletillas de Chiquito.');
      expect(el().querySelector('.intensity')?.getAttribute('aria-label')).toBe('3 de 5');
      expect(el().querySelectorAll('.intensity .dot.on').length).toBe(3);
      expect(Array.from(el().querySelectorAll('.tag')).map((t) => t.textContent)).toEqual(['humor', 'españa']);
      expect(el().textContent).toContain('Se adaptan al texto original');
    });

    it('muestra cuántos elementos tiene cada bloque', () => {
      const blocks = Array.from(el().querySelectorAll('.block')).map((b) => [
        b.querySelector('.label')?.textContent,
        b.querySelector('.count')?.textContent,
      ]);
      expect(blocks).toEqual([
        ['Diccionario directo', '20'],
        ['Comodines', '3'],
        ['Reglas regex', '4'],
        ['Inyectores', '12'],
      ]);
    });

    it('las URL son enlaces y las notas, texto, en el mismo orden que en el paquete', () => {
      const items = Array.from(el().querySelectorAll('.sources li'));
      expect(items.length).toBe(3);
      expect(items[0].querySelector('a')?.getAttribute('href')).toBe('https://github.com/jdvivar/chiquito-ipsum-api');
      expect(items[1].querySelector('a')).toBeNull();
      expect(items[1].textContent).toContain('Contenido propio de ejemplo');
      // Un esquema peligroso se muestra como texto y no como enlace.
      expect(items[2].querySelector('a')).toBeNull();
      expect(items[2].textContent).toContain('javascript:alert(1)');
    });

    it('enlaza de vuelta al listado', () => {
      expect(el().querySelector('a.back')?.getAttribute('href')).toBe('/personajes');
    });
  });

  it('un personaje sin fuentes lo dice', async () => {
    await open('eugenio', detail({ id: 'eugenio', sources: [] }));
    expect(el().querySelector('.muted')?.textContent).toContain('no declara fuentes');
    expect(el().querySelector('.sources')).toBeNull();
  });

  it('un bloque vacío se muestra con su cero', async () => {
    await open('x', detail({ id: 'x', blocks: { direct_map: 0, wildcards: 0, regex_rules: 0, injectors: 0 } }));
    expect(el().querySelectorAll('.block.empty').length).toBe(4);
    expect(el().querySelector('.count')?.textContent).toBe('0');
  });

  it('muestra la etiqueta y el aviso de mayúsculas de un paquete con preserve_case falso', async () => {
    await open('klingon', detail({ id: 'klingon', preserve_case: false, tags: [] }));
    expect(el().textContent).toContain('Se dejan tal cual están en el paquete');
    expect(el().querySelector('.tag')).toBeNull();
  });

  it('el avatar solo se enlaza si es una URL web', async () => {
    await open('a', detail({ id: 'a', avatar: 'https://example.org/a.png' }));
    expect(el().querySelector('app-source-link a')?.getAttribute('href')).toBe('https://example.org/a.png');
  });

  describe('personaje inexistente', () => {
    it('dice que no se ha encontrado y enlaza de vuelta al listado', async () => {
      await open('no-existe', { status: 404, body: { error: { code: 'not_found', message: 'personaje no encontrado' } } });
      expect(el().querySelector('h1')?.textContent).toBe('Personaje no encontrado');
      expect(el().querySelector('code')?.textContent).toBe('no-existe');
      expect(Array.from(el().querySelectorAll('a')).map((a) => a.getAttribute('href'))).toEqual(['/personajes', '/personajes']);
      expect(el().querySelector('[role="alert"]')).toBeNull();
    });
  });

  describe('otros errores', () => {
    it('muestra el error y permite reintentar', async () => {
      await open('chiquito', { status: 500, body: { error: { code: 'internal', message: 'error interno del servidor' } } });
      expect(el().querySelector('[role="alert"]')?.textContent).toContain('error interno del servidor');

      (el().querySelector('[role="alert"] button') as HTMLButtonElement).click();
      await fixture.whenStable();
      http.expectOne('/api/characters/chiquito').flush(detail());
      await fixture.whenStable();
      expect(el().querySelector('h1')?.textContent).toBe('Chiquito');
      expect(el().querySelector('[role="alert"]')).toBeNull();
    });

    it('un fallo de red se explica en lenguaje llano', async () => {
      fixture.componentRef.setInput('id', 'chiquito');
      await fixture.whenStable();
      http.expectOne('/api/characters/chiquito').error(new ProgressEvent('error'), { status: 0 });
      await fixture.whenStable();
      expect(el().querySelector('[role="alert"]')?.textContent).toContain('No se pudo conectar con el servidor');
    });
  });

  it('al cambiar el id de la ruta pide el nuevo personaje y descarta la petición anterior', async () => {
    await open('chiquito');
    const first = http.expectOne('/api/characters/chiquito');
    fixture.componentRef.setInput('id', 'eugenio');
    await fixture.whenStable();
    expect(first.cancelled).toBe(true);
    http.expectOne('/api/characters/eugenio').flush(detail({ id: 'eugenio', name: 'Eugenio' }));
    await fixture.whenStable();
    expect(el().querySelector('h1')?.textContent).toBe('Eugenio');
  });

  it('el id con caracteres especiales se pide escapado', async () => {
    fixture.componentRef.setInput('id', 'a/b');
    await fixture.whenStable();
    http.expectOne('/api/characters/a%2Fb').flush(detail({ id: 'a-b' }));
  });

  it('el texto del personaje se muestra como texto, nunca como HTML', async () => {
    await open('x', detail({ id: 'x', name: '<img src=x onerror=alert(1)>', description: '<b>negrita</b>' }));
    expect(el().querySelector('img')).toBeNull();
    expect(el().querySelector('article b')).toBeNull();
  });

  describe('confirmación de un alta', () => {
    async function navigate(state?: object) {
      TestBed.resetTestingModule();
      TestBed.configureTestingModule({
        providers: [
          provideRouter([{ path: 'personajes/:id', component: CharacterDetail }], withComponentInputBinding()),
          provideHttpClient(),
          provideHttpClientTesting(),
        ],
      });
      const harness = await RouterTestingHarness.create();
      const done = TestBed.inject(Router).navigate(['/personajes', 'yoda'], { state });
      // La página pide el personaje en cuanto se activa.
      await vi.waitFor(() => TestBed.inject(HttpTestingController).expectOne('/api/characters/yoda').flush(detail({ id: 'yoda', name: 'Yoda' })));
      await done;
      await harness.fixture.whenStable();
      return harness.routeNativeElement as HTMLElement;
    }

    it('al llegar desde un alta confirma que el personaje se ha añadido', async () => {
      const page = await navigate({ created: true });
      expect(page.querySelector('.created')?.textContent).toContain('Personaje añadido');
      expect(page.querySelector('h1')?.textContent).toBe('Yoda');
    });

    it('al llegar desde una edición confirma «Cambios guardados»', async () => {
      const page = await navigate({ saved: true });
      expect(page.querySelector('.created')?.textContent).toContain('Cambios guardados');
      expect(page.textContent).not.toContain('Personaje añadido');
    });

    it('al llegar de otra forma no muestra la confirmación', async () => {
      const page = await navigate();
      expect(page.querySelector('.created')).toBeNull();
      expect(page.querySelector('h1')?.textContent).toBe('Yoda');
    });
  });

  describe('origen y acciones', () => {
    const buttons = () => Array.from(el().querySelectorAll('button')).map((b) => b.textContent?.trim());
    const button = (text: string) => Array.from(el().querySelectorAll('button')).find((b) => b.textContent?.includes(text)) as HTMLButtonElement;
    const edit = () => Array.from(el().querySelectorAll('a.btn')).find((a) => a.textContent?.trim() === 'Editar') as HTMLAnchorElement | undefined;
    const badge = () => el().querySelector('app-origin-badge .badge')?.textContent?.trim();

    it.each([
      ['builtin', 'De serie'],
      ['custom', 'Creado por ti'],
      ['modified', 'Modificado'],
    ] as [Detail['origin'], string][])('un personaje %s lleva la etiqueta «%s»', async (origin, text) => {
      await open('chiquito', detail({ origin }));
      expect(badge()).toBe(text);
    });

    it.each(['builtin', 'custom', 'modified'] as const)(
      'un personaje %s ofrece «Editar», que enlaza con su pantalla de edición',
      async (origin) => {
        await open('chiquito', detail({ origin }));
        expect(edit()?.getAttribute('href')).toBe('/personajes/chiquito/editar');
      },
    );

    it('«Restaurar original» solo aparece en los modificados', async () => {
      await open('chiquito', detail({ origin: 'builtin' }));
      expect(buttons()).not.toContain('Restaurar original');
    });

    it('un personaje creado por ti tampoco ofrece restaurar', async () => {
      await open('chiquito', detail({ origin: 'custom' }));
      expect(buttons()).not.toContain('Restaurar original');
    });

    describe('restaurar el original', () => {
      beforeEach(async () => {
        await open('chiquito', detail({ origin: 'modified' }));
      });

      const restoreReq = () => http.expectOne('/api/characters/chiquito/override');

      it('pedir confirmación no envía nada y avisa de que se perderán los cambios', async () => {
        expect(buttons()).toContain('Restaurar original');
        button('Restaurar original').click();
        await fixture.whenStable();
        http.expectNone('/api/characters/chiquito/override');
        const confirm = el().querySelector('.confirm')!;
        expect(confirm.textContent).toContain('Se perderán los cambios');
        expect(buttons()).toEqual(expect.arrayContaining(['Sí, restaurar original', 'Cancelar']));
      });

      it('cancelar no envía nada y el personaje sigue modificado', async () => {
        button('Restaurar original').click();
        await fixture.whenStable();
        button('Cancelar').click();
        await fixture.whenStable();
        http.expectNone('/api/characters/chiquito/override');
        expect(el().querySelector('.confirm')).toBeNull();
        expect(badge()).toBe('Modificado');
        expect(buttons()).toContain('Restaurar original');
      });

      it('confirmar envía la restauración y el detalle pasa a «De serie»', async () => {
        button('Restaurar original').click();
        await fixture.whenStable();
        button('Sí, restaurar original').click();
        await fixture.whenStable();
        const req = restoreReq();
        expect(req.request.method).toBe('DELETE');
        req.flush(null, { status: 204, statusText: 'No Content' });
        await fixture.whenStable();
        // Se vuelve a pedir la ficha para mostrar el personaje como está ahora.
        http.expectOne('/api/characters/chiquito').flush(detail({ origin: 'builtin' }));
        await fixture.whenStable();
        expect(badge()).toBe('De serie');
        expect(buttons()).not.toContain('Restaurar original');
        expect(el().querySelector('.created')?.textContent).toContain('Original restaurado');
      });

      it('mientras se restaura, los botones se desactivan', async () => {
        button('Restaurar original').click();
        await fixture.whenStable();
        button('Sí, restaurar original').click();
        await fixture.whenStable();
        expect(button('Restaurando').disabled).toBe(true);
        expect(button('Cancelar').disabled).toBe(true);
        restoreReq().flush(null, { status: 204, statusText: 'No Content' });
        await fixture.whenStable();
        http.expectOne('/api/characters/chiquito').flush(detail({ origin: 'builtin' }));
      });

      it('si falla, muestra el motivo y el personaje sigue modificado', async () => {
        button('Restaurar original').click();
        await fixture.whenStable();
        button('Sí, restaurar original').click();
        await fixture.whenStable();
        restoreReq().flush({ error: { code: 'unauthorized', message: 'falta el token' } }, { status: 401, statusText: 'Unauthorized' });
        await fixture.whenStable();
        expect(el().querySelector('.restore-error')?.textContent).toContain('Token de escritura');
        expect(badge()).toBe('Modificado');
        expect(el().querySelector('.confirm')).toBeNull();
        expect(buttons()).toContain('Restaurar original');
        http.expectNone('/api/characters/chiquito');
      });

      it('un error de red al restaurar también se explica', async () => {
        button('Restaurar original').click();
        await fixture.whenStable();
        button('Sí, restaurar original').click();
        await fixture.whenStable();
        restoreReq().error(new ProgressEvent('error'), { status: 0 });
        await fixture.whenStable();
        expect(el().querySelector('.restore-error')?.textContent).toContain('No se pudo conectar');
        expect(badge()).toBe('Modificado');
      });
    });
  });
});
