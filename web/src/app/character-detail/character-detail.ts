import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { catchError, concat, map, of, switchMap } from 'rxjs';
import { ApiError, friendlyMessage } from '../services/api-error';
import { CharacterDetail as Detail } from '../services/api.types';
import { CharacterApiService } from '../services/character-api.service';
import { AutoAnimate } from '../shared/auto-animate/auto-animate';
import { OriginBadge } from '../shared/origin-badge/origin-badge';
import { SourceLink } from '../shared/source-link/source-link';

type State =
  | { kind: 'loading' }
  | { kind: 'not-found' }
  | { kind: 'error'; message: string }
  | { kind: 'ready'; character: Detail };

/** La ficha de un personaje: metadatos, cuántos elementos tiene cada bloque y de dónde sale su contenido. */
@Component({
  selector: 'app-character-detail',
  imports: [RouterLink, SourceLink, AutoAnimate, OriginBadge],
  templateUrl: './character-detail.html',
  styleUrl: './character-detail.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CharacterDetail {
  /** El `id` de la ruta (`/personajes/:id`). */
  readonly id = input.required<string>();

  private readonly api = inject(CharacterApiService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly attempt = signal(0);

  /** Verdadero si se llega desde un alta: la página de «Añadir» lo indica en el estado de la navegación. */
  private readonly navigationState = inject(Router).currentNavigation()?.extras.state;
  protected readonly created = this.navigationState?.['created'] === true;
  /** Verdadero si se llega desde una edición: la página de «Editar» lo indica en el estado de la navegación. */
  protected readonly saved = this.navigationState?.['saved'] === true;

  protected readonly state = signal<State>({ kind: 'loading' });

  /** Se está pidiendo confirmación para restaurar el original (dentro de la página, sin diálogos del navegador). */
  protected readonly confirming = signal(false);
  protected readonly restoring = signal(false);
  protected readonly restoreError = signal<string | null>(null);
  /** Verdadero tras restaurar con éxito: se avisa de que el personaje vuelve a ser el de serie. */
  protected readonly restored = signal(false);
  protected readonly levels = [1, 2, 3, 4, 5];

  protected readonly blocks = computed(() => {
    const s = this.state();
    if (s.kind !== 'ready') return [];
    const b = s.character.blocks;
    return [
      { label: 'Diccionario directo', count: b.direct_map },
      { label: 'Comodines', count: b.wildcards },
      { label: 'Reglas regex', count: b.regex_rules },
      { label: 'Inyectores', count: b.injectors },
    ];
  });

  constructor() {
    // Cada cambio de id (o un reintento) cancela la petición anterior y pide la nueva.
    toObservable(computed(() => ({ id: this.id(), attempt: this.attempt() })))
      .pipe(
        switchMap(({ id }) =>
          concat(
            of<State>({ kind: 'loading' }),
            this.api.get(id).pipe(
              map((character): State => ({ kind: 'ready', character })),
              catchError((err: ApiError) =>
                of<State>(err.code === 'not_found' ? { kind: 'not-found' } : { kind: 'error', message: friendlyMessage(err) }),
              ),
            ),
          ),
        ),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((s) => this.state.set(s));
  }

  protected retry(): void {
    this.attempt.update((n) => n + 1);
  }

  protected askRestore(): void {
    this.restoreError.set(null);
    this.restored.set(false);
    this.confirming.set(true);
  }

  protected cancelRestore(): void {
    this.confirming.set(false);
  }

  /** Envía la restauración. Solo se llega aquí tras confirmarla; si falla, el personaje sigue modificado. */
  protected confirmRestore(): void {
    if (this.restoring()) return;
    this.restoring.set(true);
    this.restoreError.set(null);
    this.api
      .restore(this.id())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.restoring.set(false);
          this.confirming.set(false);
          this.restored.set(true);
          // Se vuelve a pedir la ficha: es la forma de mostrar el personaje tal como está ahora en el servidor.
          this.retry();
        },
        error: (err: ApiError) => {
          this.restoring.set(false);
          this.confirming.set(false);
          this.restoreError.set(friendlyMessage(err));
        },
      });
  }
}
