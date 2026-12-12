import { animate, stagger } from 'motion';

/** Indica si el sistema pide movimiento reducido. */
export function prefersReducedMotion(): boolean {
  return typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
}

export interface StaggerOptions {
  /** Segundos entre la entrada de un elemento y la del siguiente. */
  step?: number;
}

/**
 * Entrada escalonada de un grupo de elementos: aparecen con un fundido y un
 * pequeño desplazamiento hacia arriba, con física de muelle, uno detrás de otro.
 * Con movimiento reducido no hace nada: los elementos ya están en su sitio.
 *
 * `run` es la función de animación; se puede sustituir en los tests.
 */
export function staggerIn(
  elements: ArrayLike<Element>,
  options: StaggerOptions = {},
  run: typeof animate = animate,
): void {
  if (elements.length === 0 || prefersReducedMotion()) return;
  run(
    Array.from(elements),
    { opacity: [0, 1], y: [12, 0] },
    { type: 'spring', stiffness: 260, damping: 28, delay: stagger(options.step ?? 0.05) },
  );
}
