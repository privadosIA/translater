import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal } from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import { LucideArrowLeft, LucideBadgeCheck, LucideRefreshCw, LucideSave, LucideTriangleAlert } from '@lucide/angular';
import { catchError, concat, map, of, switchMap } from 'rxjs';
import { ApiError, friendlyMessage } from '../services/api-error';
import { CharacterApiService } from '../services/character-api.service';
import { DraftService } from '../services/draft.service';
import { ErrorList } from '../shared/error-list/error-list';
import { JsonEditor } from '../shared/json-editor/json-editor';

type Load = { kind: 'loading' } | { kind: 'not-found' } | { kind: 'error'; message: string } | { kind: 'ready' };

/**
 * Edita un personaje que ya existe: carga su JSON exacto con su huella, se
 * modifica, se comprueba y solo entonces se puede guardar, enviando la huella
 * para no pisar cambios ajenos. Si el guardado va bien, se muestra su detalle.
 */
@Component({
  selector: 'app-character-edit',
  imports: [RouterLink, JsonEditor, ErrorList, LucideArrowLeft, LucideBadgeCheck, LucideRefreshCw, LucideSave, LucideTriangleAlert],
  providers: [DraftService],
  templateUrl: './character-edit.html',
  styleUrl: './character-edit.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CharacterEdit {
  /** El `id` de la ruta (`/personajes/:id/editar`). */
  readonly id = input.required<string>();

  protected readonly draft = inject(DraftService);
  private readonly api = inject(CharacterApiService);
  private readonly router = inject(Router);
  private readonly attempt = signal(0);

  protected readonly load = signal<Load>({ kind: 'loading' });
  protected readonly detailLink = computed(() => ['/personajes', this.id()]);

  constructor() {
    this.draft.configure({
      save: (json, ifMatch) => this.api.update(this.id(), json, ifMatch ?? undefined),
      reload: () => this.api.package(this.id()),
    });

    // Cada cambio de id (o un reintento) cancela la carga anterior y pide el paquete.
    toObservable(computed(() => ({ id: this.id(), attempt: this.attempt() })))
      .pipe(
        switchMap(({ id }) =>
          concat(
            of<Load>({ kind: 'loading' }),
            this.api.package(id).pipe(
              map((pkg): Load => {
                this.draft.load(pkg);
                return { kind: 'ready' };
              }),
              catchError((err: ApiError) =>
                of<Load>(err.code === 'not_found' ? { kind: 'not-found' } : { kind: 'error', message: friendlyMessage(err) }),
              ),
            ),
          ),
        ),
        takeUntilDestroyed(inject(DestroyRef)),
      )
      .subscribe((l) => this.load.set(l));

    effect(() => {
      const saved = this.draft.saved();
      // `saved` en el estado de la navegación hace que el detalle confirme los cambios.
      if (saved) void this.router.navigate(['/personajes', saved.id], { state: { saved: true } });
    });
  }

  protected retry(): void {
    this.attempt.update((n) => n + 1);
  }
}
