import { Component } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { AUTO_ANIMATE, AutoAnimate } from './auto-animate';

@Component({
  imports: [AutoAnimate],
  template: `<ul appAutoAnimate><li>uno</li></ul>`,
})
class Host {}

describe('AutoAnimate', () => {
  let fixture: ComponentFixture<Host>;
  let disable: ReturnType<typeof vi.fn>;
  let animate: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    disable = vi.fn();
    animate = vi.fn(() => ({ disable, enable: vi.fn(), isEnabled: () => true }));
    TestBed.configureTestingModule({ providers: [{ provide: AUTO_ANIMATE, useValue: animate }] });
    fixture = TestBed.createComponent(Host);
  });

  it('no anima nada antes del primer renderizado', () => {
    expect(animate).not.toHaveBeenCalled();
  });

  it('se activa sobre su contenedor tras el primer renderizado, con la curva del diseño', async () => {
    await fixture.whenStable();
    expect(animate).toHaveBeenCalledTimes(1);
    const [el, options] = animate.mock.calls[0];
    expect((el as HTMLElement).tagName).toBe('UL');
    expect(options).toMatchObject({ easing: 'cubic-bezier(0.16, 1, 0.3, 1)' });
    expect(options).not.toHaveProperty('disrespectUserMotionPreference');
  });

  it('se desactiva al destruirse el contenedor', async () => {
    await fixture.whenStable();
    fixture.destroy();
    expect(disable).toHaveBeenCalledTimes(1);
  });
});
