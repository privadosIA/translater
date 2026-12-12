import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { catchError, concat, map, of, switchMap } from 'rxjs';
import { ApiError, friendlyMessage } from '../services/api-error';
import { CharacterDetail as Detail } from '../services/api.types';
import { CharacterApiService } from '../services/character-api.service';
import { AutoAnimate } from '../shared/auto-animate/auto-animate';
import { SourceLink } from '../shared/source-link/source-link';

type State =
  | { kind: 'loading' }
  | { kind: 'not-found' }
  | { kind: 'error'; message: string }
  | { kind: 'ready'; character: Detail };

/** La ficha de un personaje: metadatos, cuántos elementos tiene cada bloque y de dónde sale su contenido. */
@Component({
  selector: 'app-character-detail',
  imports: [RouterLink, SourceLink, AutoAnimate],
  templateUrl: './character-detail.html',
  styleUrl: './character-detail.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CharacterDetail {
  /** El `id` de la ruta (`/personajes/:id`). */
  readonly id = input.required<string>();

  private readonly api = inject(CharacterApiService);
  private readonly attempt = signal(0);

  /** Verdadero si se llega desde un alta: la página de «Añadir» lo indica en el estado de la navegación. */
  protected readonly created = inject(Router).currentNavigation()?.extras.state?.['created'] === true;

  protected readonly state = signal<State>({ kind: 'loading' });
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
        takeUntilDestroyed(inject(DestroyRef)),
      )
      .subscribe((s) => this.state.set(s));
  }

  protected retry(): void {
    this.attempt.update((n) => n + 1);
  }
}
