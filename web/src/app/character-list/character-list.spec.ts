import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { CharacterSummary } from '../services/api.types';
import { CharacterList } from './character-list';

const summary = (id: string, extra: Partial<CharacterSummary> = {}): CharacterSummary => ({
  id,
  name: id[0].toUpperCase() + id.slice(1),
  description: `Descripción de ${id}`,
  default_intensity: 3,
  tags: [],
  origin: 'builtin',
  ...extra,
});

describe('CharacterList', () => {
  let fixture: ComponentFixture<CharacterList>;
  let http: HttpTestingController;
  const el = () => fixture.nativeElement as HTMLElement;

  beforeEach(() => {
    // Sin animaciones de entrada en las pruebas: movimiento reducido.
    vi.stubGlobal('matchMedia', (q: string) => ({ matches: q.includes('prefers-reduced-motion'), media: q }));
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()],
    });
    http = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(CharacterList);
  });

  afterEach(() => {
    http.verify();
    vi.unstubAllGlobals();
  });

  async function respond(list: CharacterSummary[]) {
    http.expectOne('/api/characters').flush({ characters: list });
    await fixture.whenStable();
  }

  const names = () => Array.from(el().querySelectorAll('.card .name')).map((n) => n.textContent);

  it('mientras carga lo dice y no muestra tarjetas', async () => {
    await fixture.whenStable();
    expect(el().querySelector('[role="status"]')?.textContent).toContain('Cargando');
    expect(el().querySelector('.card')).toBeNull();
    http.expectOne('/api/characters');
  });

  describe('con personajes', () => {
    it('los muestra ordenados por id con todos sus metadatos', async () => {
      await fixture.whenStable();
      await respond([
        summary('eugenio', { tags: ['humor', 'chistes'], default_intensity: 2 }),
        summary('chiquito', { default_intensity: 5, tags: ['españa'] }),
      ]);
      expect(names()).toEqual(['Chiquito', 'Eugenio']);

      const first = el().querySelector('.card')!;
      expect(first.querySelector('.id')?.textContent).toBe('chiquito');
      expect(first.querySelector('.description')?.textContent).toBe('Descripción de chiquito');
      expect(first.querySelector('.tag')?.textContent).toBe('españa');
      expect(first.querySelector('[role="img"]')?.getAttribute('aria-label')).toBe('Intensidad por defecto 5 de 5');
      expect(first.querySelectorAll('.dot.on').length).toBe(5);
      expect(el().querySelectorAll('.card')[1].querySelectorAll('.dot.on').length).toBe(2);
      expect(el().querySelectorAll('.card')[1].querySelectorAll('.tag').length).toBe(2);
    });

    it('cada tarjeta enlaza con el detalle de su personaje', async () => {
      await fixture.whenStable();
      await respond([summary('chiquito'), summary('klingon')]);
      const links = Array.from(el().querySelectorAll('a.card')).map((a) => a.getAttribute('href'));
      expect(links).toEqual(['/personajes/chiquito', '/personajes/klingon']);
      expect(el().querySelector('[role="status"]')).toBeNull();
    });

    it('un personaje sin etiquetas no pinta el bloque de etiquetas', async () => {
      await fixture.whenStable();
      await respond([summary('yoda')]);
      expect(el().querySelector('.tags')).toBeNull();
    });

    it('el texto del personaje se muestra como texto, nunca como HTML', async () => {
      await fixture.whenStable();
      await respond([summary('x', { name: '<img src=x onerror=alert(1)>', description: '<b>negrita</b>' })]);
      expect(el().querySelector('.card img')).toBeNull();
      expect(el().querySelector('.card b')).toBeNull();
      expect(el().querySelector('.name')?.textContent).toContain('<img');
    });
  });

  describe('origen', () => {
    it('cada tarjeta muestra la etiqueta que corresponde a su origen', async () => {
      await fixture.whenStable();
      await respond([
        summary('chiquito', { origin: 'modified' }),
        summary('eugenio', { origin: 'builtin' }),
        summary('yoda', { origin: 'custom' }),
      ]);
      const badges = Array.from(el().querySelectorAll('.card')).map((card) => [
        card.querySelector('.name')?.textContent,
        card.querySelector('app-origin-badge .badge')?.textContent?.trim(),
      ]);
      expect(badges).toEqual([
        ['Chiquito', 'Modificado'],
        ['Eugenio', 'De serie'],
        ['Yoda', 'Creado por ti'],
      ]);
    });
  });

  describe('catálogo vacío', () => {
    it('lo dice y ofrece añadir un personaje', async () => {
      await fixture.whenStable();
      await respond([]);
      expect(el().querySelector('.empty')?.textContent).toContain('Todavía no hay ningún personaje');
      expect(el().querySelector('.empty a')?.getAttribute('href')).toBe('/anadir');
      expect(el().querySelector('.card')).toBeNull();
    });
  });

  describe('catálogo no disponible', () => {
    const fail = async (status: number, body: string | object) => {
      http.expectOne('/api/characters').flush(body, { status, statusText: 'x' });
      await fixture.whenStable();
    };

    it('muestra el error con una acción de reintentar', async () => {
      await fixture.whenStable();
      await fail(500, { error: { code: 'internal', message: 'error interno del servidor' } });
      const problem = el().querySelector('[role="alert"]')!;
      expect(problem.textContent).toContain('error interno del servidor');
      expect(problem.querySelector('button')?.textContent).toContain('Reintentar');
      expect(el().querySelector('.card')).toBeNull();
    });

    it('un fallo de red se explica en lenguaje llano', async () => {
      await fixture.whenStable();
      http.expectOne('/api/characters').error(new ProgressEvent('error'), { status: 0 });
      await fixture.whenStable();
      expect(el().querySelector('[role="alert"]')?.textContent).toContain('No se pudo conectar con el servidor');
    });

    it('al reintentar vuelve a pedir el catálogo y, si responde, lo muestra', async () => {
      await fixture.whenStable();
      await fail(500, { error: { code: 'internal', message: 'error interno del servidor' } });

      (el().querySelector('[role="alert"] button') as HTMLButtonElement).click();
      await fixture.whenStable();
      expect(el().querySelector('[role="status"]')).not.toBeNull(); // vuelve a «Cargando»
      expect(el().querySelector('[role="alert"]')).toBeNull();

      await respond([summary('chiquito')]);
      expect(names()).toEqual(['Chiquito']);
      expect(el().querySelector('[role="alert"]')).toBeNull();
    });

    it('si el reintento también falla, sigue el error y se puede reintentar otra vez', async () => {
      await fixture.whenStable();
      await fail(502, 'Bad Gateway');
      (el().querySelector('[role="alert"] button') as HTMLButtonElement).click();
      await fixture.whenStable();
      await fail(500, { error: { code: 'internal', message: 'error interno del servidor' } });
      expect(el().querySelector('[role="alert"] button')).not.toBeNull();
    });
  });
});
