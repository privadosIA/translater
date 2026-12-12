import { ComponentFixture, TestBed } from '@angular/core/testing';
import { CharacterOrigin } from '../../services/api.types';
import { OriginBadge } from './origin-badge';

describe('OriginBadge', () => {
  let fixture: ComponentFixture<OriginBadge>;
  const badge = () => (fixture.nativeElement as HTMLElement).querySelector('.badge') as HTMLElement;

  async function show(origin: CharacterOrigin) {
    fixture.componentRef.setInput('origin', origin);
    await fixture.whenStable();
  }

  beforeEach(() => {
    fixture = TestBed.createComponent(OriginBadge);
  });

  it.each([
    ['builtin', 'De serie'],
    ['custom', 'Creado por ti'],
    ['modified', 'Modificado'],
  ] as [CharacterOrigin, string][])('el origen %s se muestra como «%s»', async (origin, text) => {
    await show(origin);
    expect(badge().textContent?.trim()).toBe(text);
    expect(badge().getAttribute('data-origin')).toBe(origin);
  });

  it('cambia la etiqueta cuando cambia el origen', async () => {
    await show('builtin');
    await show('modified');
    expect(badge().textContent?.trim()).toBe('Modificado');
  });
});
