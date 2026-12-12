import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterRenderEffect, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { RouterLink } from '@angular/router';
import { ApiError, friendlyMessage } from '../services/api-error';
import { CharacterSummary } from '../services/api.types';
import { CharacterApiService } from '../services/character-api.service';
import { AutoAnimate } from '../shared/auto-animate/auto-animate';
import { OriginBadge } from '../shared/origin-badge/origin-badge';
import { staggerIn } from '../shared/motion/stagger-in';

type State =
  | { kind: 'loading' }
  | { kind: 'error'; message: string }
  | { kind: 'ready'; characters: CharacterSummary[] };

/** El catálogo de personajes: tarjetas ordenadas por id, con estados de carga, vacío y error. */
@Component({
  selector: 'app-character-list',
  imports: [RouterLink, AutoAnimate, OriginBadge],
  templateUrl: './character-list.html',
  styleUrl: './character-list.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CharacterList {
  private readonly api = inject(CharacterApiService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  protected readonly state = signal<State>({ kind: 'loading' });
  protected readonly levels = [1, 2, 3, 4, 5];

  constructor() {
    this.load();

    // Las tarjetas entran una detrás de otra la primera vez que hay datos.
    afterRenderEffect(() => {
      if (this.state().kind === 'ready') staggerIn(this.host.nativeElement.querySelectorAll('.card'));
    });
  }

  protected load(): void {
    this.state.set({ kind: 'loading' });
    this.api
      .list()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        // La API ya los devuelve ordenados por id; se ordena también aquí por si no fuera así.
        next: (list) => this.state.set({ kind: 'ready', characters: [...list].sort((a, b) => a.id.localeCompare(b.id)) }),
        error: (err: ApiError) => this.state.set({ kind: 'error', message: friendlyMessage(err) }),
      });
  }
}
