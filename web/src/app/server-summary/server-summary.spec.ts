import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CharacterSummary, Health } from '../services/api.types';
import { DemoService } from '../services/demo.service';
import { ServerSummary } from './server-summary';

const summary = (id: string, origin?: CharacterSummary['origin']): CharacterSummary =>
  ({ id, name: id, description: 'd', default_intensity: 3, tags: [], origin }) as CharacterSummary;

const health = (extra: Partial<Health> = {}): Health => ({ status: 'ok', characters: 3, writes_enabled: true, can_create: true, ...extra });

describe('ServerSummary', () => {
  let fixture: ComponentFixture<ServerSummary>;
  let http: HttpTestingController;
  let demo: DemoService;
  const el = () => fixture.nativeElement as HTMLElement;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [DemoService, provideHttpClient(), provideHttpClientTesting()] });
    http = TestBed.inject(HttpTestingController);
    demo = TestBed.inject(DemoService);
    fixture = TestBed.createComponent(ServerSummary);
  });

  afterEach(() => http.verify());

  async function load(characters: CharacterSummary[], h: Health | 'error' = health(), listFails = false) {
    demo.load();
    const list = http.expectOne('/api/characters');
    if (listFails) list.error(new ProgressEvent('error'), { status: 0 });
    else list.flush({ characters });
    const hr = http.expectOne('/api/health');
    if (h === 'error') hr.error(new ProgressEvent('error'), { status: 0 });
    else hr.flush(h);
    await fixture.whenStable();
  }

  it('mientras carga lo indica', async () => {
    demo.load();
    await fixture.whenStable();
    expect(el().querySelector('[role="status"]')?.textContent).toContain('Consultando');
    http.expectOne('/api/characters');
    http.expectOne('/api/health');
  });

  it('un servidor con escritura muestra los personajes por origen y que se puede crear y modificar', async () => {
    await load([summary('a', 'builtin'), summary('b', 'builtin'), summary('c', 'custom'), summary('d', 'modified')]);
    expect(el().querySelector('.total')?.textContent).toBe('4');
    expect(el().querySelector('.origins')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('2 de serie · 1 creado · 1 modificado');
    expect(el().querySelector('.write')?.textContent).toContain('se pueden crear y modificar');
    expect(el().querySelector('.write')?.classList.contains('on')).toBe(true);
  });

  it('usa el plural cuando hay varios creados o modificados', async () => {
    await load([summary('a', 'custom'), summary('b', 'custom'), summary('c', 'modified'), summary('d', 'modified')]);
    expect(el().querySelector('.origins')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('0 de serie · 2 creados · 2 modificados');
  });

  it('un servidor sin token es de solo lectura', async () => {
    await load([summary('a', 'builtin')], health({ writes_enabled: false, can_create: false }));
    expect(el().querySelector('.write')?.textContent).toContain('Solo lectura');
    expect(el().querySelector('.write')?.classList.contains('on')).toBe(false);
  });

  it('con token pero sin carpeta de personajes explica que no se puede crear', async () => {
    await load([summary('a', 'builtin')], health({ can_create: false }));
    expect(el().querySelector('.write')?.textContent).toContain('sin carpeta de personajes');
  });

  it('un servidor sin «origin» en el listado muestra solo el total', async () => {
    await load([summary('a'), summary('b'), summary('c')]);
    expect(el().querySelector('.total')?.textContent).toBe('3');
    expect(el().querySelector('.origins')).toBeNull();
  });

  it('un catálogo vacío muestra cero y no inventa orígenes', async () => {
    await load([]);
    expect(el().querySelector('.total')?.textContent).toBe('0');
    expect(el().querySelector('.origins')).toBeNull();
  });

  it('si falla la salud, muestra que el servidor no responde con una acción de reintentar', async () => {
    await load([summary('a', 'builtin')], 'error');
    expect(el().querySelector('[role="alert"]')?.textContent).toContain('no responde');
    expect(el().querySelector('.facts')).toBeNull();

    el().querySelector<HTMLButtonElement>('[role="alert"] button')!.click();
    await fixture.whenStable();
    http.expectOne('/api/characters').flush({ characters: [summary('a', 'builtin')] });
    http.expectOne('/api/health').flush(health());
    await fixture.whenStable();
    expect(el().querySelector('[role="alert"]')).toBeNull();
    expect(el().querySelector('.total')?.textContent).toBe('1');
  });

  it('si falla el listado, también', async () => {
    await load([], health(), true);
    expect(el().querySelector('[role="alert"]')?.textContent).toContain('no responde');
  });
});
