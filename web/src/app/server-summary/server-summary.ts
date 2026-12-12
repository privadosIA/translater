import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { LucideServer } from '@lucide/angular';
import { DemoService } from '../services/demo.service';

/**
 * El estado del servidor de un vistazo: cuántos personajes hay y de qué origen,
 * si admite escritura y si se pueden crear personajes. Usa el catálogo y la
 * salud que ya carga la demo (`DemoService`), así que no pide nada dos veces.
 */
@Component({
  selector: 'app-server-summary',
  imports: [LucideServer],
  templateUrl: './server-summary.html',
  styleUrl: './server-summary.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ServerSummary {
  protected readonly demo = inject(DemoService);

  /** El servidor no responde si falla el listado o la salud. */
  protected readonly unreachable = computed(() => this.demo.catalog().kind === 'error' || this.demo.health().kind === 'error');
  protected readonly loading = computed(() => !this.unreachable() && (this.demo.catalog().kind === 'loading' || this.demo.health().kind === 'loading'));

  /** Personajes por origen, o null si el servidor no informa del origen (solo se muestra el total). */
  protected readonly origins = computed(() => {
    const list = this.demo.characters();
    if (list.length === 0 || list.some((c) => !c.origin)) return null;
    return {
      builtin: list.filter((c) => c.origin === 'builtin').length,
      custom: list.filter((c) => c.origin === 'custom').length,
      modified: list.filter((c) => c.origin === 'modified').length,
    };
  });

  protected readonly health = computed(() => {
    const h = this.demo.health();
    return h.kind === 'ready' ? h.health : null;
  });
}
