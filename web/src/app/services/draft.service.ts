import { DestroyRef, Injectable, computed, inject, signal } from '@angular/core';
import { Subscription } from 'rxjs';
import { ApiError, friendlyMessage } from './api-error';
import { CharacterDetail, Problem } from './api.types';
import { CharacterApiService } from './character-api.service';

/**
 * Estado de la comprobación del borrador.
 *
 * `valid`, `invalid` y `failed` valen solo para la versión del texto que se
 * comprobó: cualquier edición posterior los convierte en `idle`.
 */
export type CheckStatus =
  | { kind: 'idle' }
  | { kind: 'checking' }
  | { kind: 'valid' }
  | { kind: 'invalid'; errors: Problem[] }
  | { kind: 'failed'; message: string };

type Stored = { kind: 'idle' | 'checking' } | { version: number; result: Exclude<CheckStatus, { kind: 'idle' | 'checking' }> };

/**
 * El borrador de un personaje: su texto JSON y el resultado de comprobarlo.
 *
 * No es un singleton: cada página lo declara en sus `providers`, de modo que el
 * borrador de «Comprobar» y el de «Añadir» son independientes y desaparecen al
 * salir de la página.
 *
 * `canSave` es verdadero solo si el texto actual es exactamente el que se
 * comprobó y el resultado fue válido. Cada cambio del texto invalida el
 * resultado, aunque luego se deshaga: hay que volver a comprobar.
 */
@Injectable()
export class DraftService {
  private readonly api = inject(CharacterApiService);

  private readonly textValue = signal('');
  private readonly version = signal(0);
  private readonly stored = signal<Stored>({ kind: 'idle' });

  private checkSub?: Subscription;
  private saveSub?: Subscription;

  /** El texto del borrador. Se cambia con [edit]. */
  readonly text = this.textValue.asReadonly();

  /** Resultado de la última comprobación, solo si sigue siendo válido para el texto actual. */
  readonly status = computed<CheckStatus>(() => {
    const s = this.stored();
    if ('kind' in s) return s;
    return s.version === this.version() ? s.result : { kind: 'idle' };
  });

  readonly saving = signal(false);
  /** Por qué ha fallado el último intento de guardar, si no es un error de validación. */
  readonly saveError = signal<string | null>(null);
  /** El personaje creado, cuando el alta ha ido bien. */
  readonly saved = signal<CharacterDetail | null>(null);

  readonly canSave = computed(() => this.status().kind === 'valid' && !this.saving());

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      this.checkSub?.unsubscribe();
      this.saveSub?.unsubscribe();
    });
  }

  /** Cambia el texto. Cualquier cambio invalida el resultado de la comprobación. */
  edit(text: string): void {
    if (text === this.textValue()) return;
    this.textValue.set(text);
    this.version.update((v) => v + 1);
    this.saveError.set(null);
  }

  /** Comprueba el texto actual. Una comprobación nueva cancela la anterior. */
  check(): void {
    this.checkSub?.unsubscribe();
    const version = this.version();
    this.stored.set({ kind: 'checking' });
    this.saveError.set(null);

    this.checkSub = this.api.check(this.textValue()).subscribe({
      next: (r) => this.stored.set({ version, result: r.valid ? { kind: 'valid' } : { kind: 'invalid', errors: r.errors } }),
      error: (err: ApiError) => this.stored.set({ version, result: { kind: 'failed', message: friendlyMessage(err) } }),
    });
  }

  /** Guarda el personaje. No hace nada si el texto actual no se ha comprobado con éxito. */
  save(): void {
    if (!this.canSave()) return;
    const version = this.version();
    this.saving.set(true);
    this.saveError.set(null);

    this.saveSub = this.api.create(this.textValue()).subscribe({
      next: (character) => {
        this.saving.set(false);
        this.saved.set(character);
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        if (err.code === 'invalid_character') {
          // El servidor lo rechaza aunque la comprobación dijera que sí: se muestran sus errores y no se da el alta por hecha.
          this.stored.set({ version, result: { kind: 'invalid', errors: err.details } });
        } else {
          this.saveError.set(friendlyMessage(err));
        }
      },
    });
  }
}
