import { DestroyRef, Directive, ElementRef, InjectionToken, afterNextRender, inject } from '@angular/core';
import autoAnimate from '@formkit/auto-animate';

/** La función que anima los cambios de un contenedor. Es un token para poder sustituirla en los tests. */
export const AUTO_ANIMATE = new InjectionToken<typeof autoAnimate>('autoAnimate', {
  providedIn: 'root',
  factory: () => autoAnimate,
});

/**
 * `appAutoAnimate`: anima la entrada, salida y movimiento de los hijos de un
 * contenedor (listas, tarjetas, bloques con `@if` / `@for`) con la curva con
 * efecto muelle del diseño. auto-animate respeta `prefers-reduced-motion`: si el
 * usuario pide movimiento reducido, no anima.
 *
 * ```html
 * <ul appAutoAnimate> @for (item of items(); track item.id) { <li>…</li> } </ul>
 * ```
 */
@Directive({ selector: '[appAutoAnimate]' })
export class AutoAnimate {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly animate = inject(AUTO_ANIMATE);
  private readonly destroyRef = inject(DestroyRef);

  constructor() {
    afterNextRender(() => {
      const controller = this.animate(this.host.nativeElement, {
        duration: 280,
        easing: 'cubic-bezier(0.16, 1, 0.3, 1)',
      });
      this.destroyRef.onDestroy(() => controller.disable());
    });
  }
}
