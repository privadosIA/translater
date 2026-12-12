import { DestroyRef, Injectable, computed, inject, signal } from '@angular/core';
import { Observable, Subscription, map } from 'rxjs';
import { ApiError, friendlyMessage } from './api-error';
import { CharacterDetail, CharacterPackage, Problem } from './api.types';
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

/**
 * Lo que hace una página para guardar el borrador: `create` en Añadir, `update` en
 * Editar. Recibe el texto exacto y la huella con la que se cargó (`null` si no hay
 * que exigirla) y devuelve el personaje guardado y, si procede, su huella nueva.
 */
export type SaveAction = (json: string, ifMatch: string | null) => Observable<{ detail: CharacterDetail; etag?: string }>;

/** Cómo recargar la versión actual del personaje que se está editando. */
export type ReloadAction = () => Observable<CharacterPackage>;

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

  /** Por defecto se da de alta un personaje nuevo; Editar la sustituye con [configure]. */
  private saveAction: SaveAction = (json) => this.api.create(json).pipe(map((detail) => ({ detail })));
  private reloadAction?: ReloadAction;

  private readonly textValue = signal('');
  private readonly version = signal(0);
  private readonly stored = signal<Stored>({ kind: 'idle' });

  private checkSub?: Subscription;
  private saveSub?: Subscription;
  private reloadSub?: Subscription;

  /** El texto del borrador. Se cambia con [edit]. */
  readonly text = this.textValue.asReadonly();

  /** Resultado de la última comprobación, solo si sigue siendo válido para el texto actual. */
  readonly status = computed<CheckStatus>(() => {
    const s = this.stored();
    if ('kind' in s) return s;
    return s.version === this.version() ? s.result : { kind: 'idle' };
  });

  /** La huella del paquete con el que se abrió la edición; se envía al guardar para no pisar cambios ajenos. */
  readonly etag = signal<string | null>(null);
  /** Verdadero si el servidor rechazó el guardado porque el personaje cambió mientras se editaba. */
  readonly conflict = signal(false);
  readonly reloading = signal(false);

  readonly saving = signal(false);
  /** Por qué ha fallado el último intento de guardar, si no es un error de validación. */
  readonly saveError = signal<string | null>(null);
  /** El personaje creado, cuando el alta ha ido bien. */
  readonly saved = signal<CharacterDetail | null>(null);

  readonly canSave = computed(() => this.status().kind === 'valid' && !this.saving() && !this.reloading());

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      this.checkSub?.unsubscribe();
      this.saveSub?.unsubscribe();
      this.reloadSub?.unsubscribe();
    });
  }

  /** Cambia lo que hace «guardar» y, si hay, cómo recargar la versión actual. Sin llamarlo, se da de alta un personaje. */
  configure(options: { save?: SaveAction; reload?: ReloadAction }): void {
    if (options.save) this.saveAction = options.save;
    this.reloadAction = options.reload;
  }

  /** Carga el paquete de un personaje como texto del borrador, con su huella, y borra el estado anterior. */
  load(pkg: CharacterPackage): void {
    this.checkSub?.unsubscribe();
    this.textValue.set(pkg.json);
    this.version.update((v) => v + 1);
    this.stored.set({ kind: 'idle' });
    this.etag.set(pkg.etag || null);
    this.conflict.set(false);
    this.saveError.set(null);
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

  /** Guarda el personaje con la huella cargada. No hace nada si el texto actual no se ha comprobado con éxito. */
  save(): void {
    this.run(this.etag());
  }

  /** Tras un conflicto, guarda el texto comprobado sin exigir la huella: sobrescribe la versión del servidor. */
  saveAnyway(): void {
    this.run(null);
  }

  /** Tras un conflicto, descarta el texto y carga la versión que hay ahora en el servidor, con su huella. */
  reloadCurrent(): void {
    if (!this.reloadAction || this.reloading()) return;
    this.reloadSub?.unsubscribe();
    this.reloading.set(true);
    this.saveError.set(null);
    this.reloadSub = this.reloadAction().subscribe({
      next: (pkg) => {
        this.reloading.set(false);
        this.load(pkg);
      },
      error: (err: ApiError) => {
        this.reloading.set(false);
        this.saveError.set(friendlyMessage(err));
      },
    });
  }

  private run(ifMatch: string | null): void {
    if (!this.canSave()) return;
    const version = this.version();
    this.saving.set(true);
    this.saveError.set(null);

    this.saveSub = this.saveAction(this.textValue(), ifMatch).subscribe({
      next: ({ detail, etag }) => {
        this.saving.set(false);
        this.conflict.set(false);
        if (etag) this.etag.set(etag);
        this.saved.set(detail);
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        if (err.code === 'invalid_character') {
          // El servidor lo rechaza aunque la comprobación dijera que sí: se muestran sus errores y no se da el cambio por hecho.
          this.stored.set({ version, result: { kind: 'invalid', errors: err.details } });
        } else if (err.code === 'precondition_failed') {
          // El texto de la persona se conserva tal cual; la página ofrece cargar la versión actual o guardar de todos modos.
          this.conflict.set(true);
        } else {
          this.saveError.set(friendlyMessage(err));
        }
      },
    });
  }
}
