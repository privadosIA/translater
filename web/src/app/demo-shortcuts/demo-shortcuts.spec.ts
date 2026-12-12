import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { CharacterSummary } from '../services/api.types';
import { DemoShortcuts } from './demo-shortcuts';

const chiquito: CharacterSummary = { id: 'chiquito', name: 'Chiquito', description: 'd', default_intensity: 3, tags: [], origin: 'builtin' };

describe('DemoShortcuts', () => {
  let fixture: ComponentFixture<DemoShortcuts>;
  const links = () => Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('a')).map((a) => [a.textContent?.trim(), a.getAttribute('href')]);

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    fixture = TestBed.createComponent(DemoShortcuts);
  });

  it('con un personaje elegido ofrece su detalle, su edición, añadir y la documentación', async () => {
    fixture.componentRef.setInput('character', chiquito);
    await fixture.whenStable();
    expect(links()).toEqual([
      ['Ver el detalle de Chiquito', '/personajes/chiquito'],
      ['Editar Chiquito', '/personajes/chiquito/editar'],
      ['Añadir un personaje', '/anadir'],
      ['Documentación de la API', '/api/docs'],
    ]);
  });

  it('sin personaje solo ofrece añadir y la documentación', async () => {
    await fixture.whenStable();
    expect(links().map((l) => l[1])).toEqual(['/anadir', '/api/docs']);
  });

  it('la documentación se abre en otra pestaña sin dar acceso a esta', async () => {
    await fixture.whenStable();
    const docs = (fixture.nativeElement as HTMLElement).querySelector('a[href="/api/docs"]')!;
    expect(docs.getAttribute('target')).toBe('_blank');
    expect(docs.getAttribute('rel')).toBe('noopener noreferrer');
  });

  it('el acceso se actualiza al cambiar de personaje', async () => {
    fixture.componentRef.setInput('character', chiquito);
    await fixture.whenStable();
    fixture.componentRef.setInput('character', { ...chiquito, id: 'klingon', name: 'Klingon' });
    await fixture.whenStable();
    expect(links()[1]).toEqual(['Editar Klingon', '/personajes/klingon/editar']);
  });
});
