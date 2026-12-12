import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Problem } from '../../services/api.types';
import { ErrorList } from './error-list';

describe('ErrorList', () => {
  let fixture: ComponentFixture<ErrorList>;
  const el = () => fixture.nativeElement as HTMLElement;

  async function show(errors: Problem[]) {
    fixture.componentRef.setInput('errors', errors);
    await fixture.whenStable();
  }

  beforeEach(() => {
    fixture = TestBed.createComponent(ErrorList);
  });

  it('lista varios errores en orden, con archivo, ruta y mensaje', async () => {
    await show([
      { file: 'entrada', path: 'meta.default_intensity', message: 'la intensidad debe estar entre 1 y 5 (hay 9)' },
      { file: 'entrada', path: 'regex_rules[0].pattern', message: 'patrón inválido' },
      { file: 'yoda.json', path: 'direct_map["hola"]', message: 'debe tener al menos una alternativa' },
    ]);
    const items = el().querySelectorAll('li');
    expect(items.length).toBe(3);
    expect(items[0].querySelector('.path')?.textContent).toBe('meta.default_intensity');
    expect(items[1].querySelector('.path')?.textContent).toBe('regex_rules[0].pattern');
    expect(items[2].querySelector('.file')?.textContent).toBe('yoda.json');
    expect(items[2].querySelector('.path')?.textContent).toBe('direct_map["hola"]');
    expect(items[2].querySelector('.message')?.textContent).toContain('al menos una alternativa');
  });

  it('muestra solo el mensaje cuando el error no tiene ruta', async () => {
    await show([{ file: 'entrada', message: 'JSON mal formado: termina antes de tiempo' }]);
    const item = el().querySelector('li')!;
    expect(item.querySelector('.path')).toBeNull();
    expect(item.querySelector('.message')?.textContent).toContain('JSON mal formado');
  });

  it('anuncia el resultado a los lectores de pantalla', async () => {
    await show([{ file: 'entrada', path: 'meta.id', message: 'x' }]);
    const region = el().querySelector('[role="alert"]')!;
    expect(region).not.toBeNull();
    const title = region.querySelector('h3')!;
    expect(region.getAttribute('aria-labelledby')).toBe(title.id);
    expect(title.textContent).toBe('Se ha encontrado 1 error');
  });

  it('cuenta los errores en plural', async () => {
    await show([
      { file: 'entrada', message: 'a' },
      { file: 'entrada', message: 'b' },
    ]);
    expect(el().querySelector('h3')?.textContent).toBe('Se han encontrado 2 errores');
  });

  it('no pinta nada si no hay errores', async () => {
    await show([]);
    expect(el().querySelector('[role="alert"]')).toBeNull();
    expect(el().textContent?.trim()).toBe('');
  });

  it('muestra los mensajes como texto, nunca como HTML', async () => {
    await show([{ file: 'entrada', path: 'meta.id', message: '<img src=x onerror=alert(1)>' }]);
    expect(el().querySelector('img')).toBeNull();
    expect(el().querySelector('.message')?.textContent).toContain('<img');
  });
});
