import { DOCUMENT } from '@angular/common';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { App } from './app';
import { routes } from './app.routes';
import { CharacterAdd } from './character-add/character-add';
import { CharacterCheck } from './character-check/character-check';
import { CharacterDetail } from './character-detail/character-detail';
import { CharacterList } from './character-list/character-list';
import { NotFound } from './not-found/not-found';
import { TranslateDemo } from './translate-demo/translate-demo';

describe('App', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()] });
  });

  it('muestra la navegación principal, el campo del token y un hueco para la página', async () => {
    const fixture = TestBed.createComponent(App);
    await fixture.whenStable();
    const el = fixture.nativeElement as HTMLElement;

    const links = Array.from(el.querySelectorAll('nav a')).map((a) => [a.textContent?.trim(), a.getAttribute('href')]);
    expect(links).toEqual([
      ['Inicio', '/'],
      ['Personajes', '/personajes'],
      ['Comprobar', '/comprobar'],
      ['Añadir', '/anadir'],
    ]);
    expect(el.querySelector('nav')?.getAttribute('aria-label')).toBe('Principal');
    expect(el.querySelector('app-token-field input[type="password"]')).not.toBeNull();
    expect(el.querySelector('main#contenido router-outlet')).not.toBeNull();
    expect(el.querySelector('a.skip')?.getAttribute('href')).toBe('#contenido');
  });

  const activeLinks = (fixture: { nativeElement: unknown }) =>
    Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('nav a.active')).map((a) => a.textContent?.trim());

  it('en el inicio está marcado «Inicio» y solo ese', async () => {
    const harness = await RouterTestingHarness.create();
    const fixture = TestBed.createComponent(App);
    await harness.navigateByUrl('/');
    await fixture.whenStable();
    expect(activeLinks(fixture)).toEqual(['Inicio']);
    expect((fixture.nativeElement as HTMLElement).querySelector('nav a.active')?.getAttribute('aria-current')).toBe('page');
  });

  it('en el listado está marcado «Personajes» y solo ese', async () => {
    const harness = await RouterTestingHarness.create();
    const fixture = TestBed.createComponent(App);
    await harness.navigateByUrl('/personajes');
    await fixture.whenStable();
    expect(activeLinks(fixture)).toEqual(['Personajes']);
  });

  it('en el detalle de un personaje sigue marcado «Personajes»', async () => {
    const harness = await RouterTestingHarness.create();
    const fixture = TestBed.createComponent(App);
    await harness.navigateByUrl('/personajes/yoda');
    await fixture.whenStable();
    expect(activeLinks(fixture)).toEqual(['Personajes']);
  });

  it('marca la sección activa en la navegación', async () => {
    const harness = await RouterTestingHarness.create();
    const fixture = TestBed.createComponent(App);
    await harness.navigateByUrl('/comprobar');
    await fixture.whenStable();
    const active = (fixture.nativeElement as HTMLElement).querySelector('nav a.active');
    expect(active?.textContent?.trim()).toBe('Comprobar');
    expect(active?.getAttribute('aria-current')).toBe('page');
  });
});

describe('rutas', () => {
  let harness: RouterTestingHarness;

  beforeEach(async () => {
    TestBed.configureTestingModule({ providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()] });
    harness = await RouterTestingHarness.create();
  });

  it.each([
    ['/', TranslateDemo, 'Traducir'],
    ['/personajes', CharacterList, 'Personajes'],
    ['/personajes/yoda', CharacterDetail, 'Detalle del personaje'],
    ['/comprobar', CharacterCheck, 'Comprobar un JSON'],
    ['/anadir', CharacterAdd, 'Añadir un personaje'],
  ])('%s carga su componente', async (url, component, title) => {
    const instance = await harness.navigateByUrl(url);
    expect(instance).toBeInstanceOf(component);
    expect(TestBed.inject(DOCUMENT).title).toBe(title);
  });

  it('una ruta desconocida muestra «no encontrado»', async () => {
    const instance = await harness.navigateByUrl('/esto/no/existe');
    expect(instance).toBeInstanceOf(NotFound);
    expect((harness.routeNativeElement as HTMLElement).querySelector('h1')?.textContent).toBe('No encontrado');
    expect(TestBed.inject(DOCUMENT).title).toBe('No encontrado');
  });
});
