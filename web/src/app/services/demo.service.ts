import { DestroyRef, Injectable, computed, inject, signal } from '@angular/core';
import { Subscription, forkJoin, map, of, catchError } from 'rxjs';
import { ApiError, friendlyMessage } from './api-error';
import { CharacterSummary, Health, TranslateResult } from './api.types';
import { CharacterApiService } from './character-api.service';

/** Tamaño máximo del texto de una traducción: el mismo que acepta la API. */
export const MAX_TEXT_BYTES = 50_000;

/** Las semillas son enteros que JavaScript representa sin perder precisión. */
export const MAX_SEED = Number.MAX_SAFE_INTEGER;

export type Catalog =
  | { kind: 'loading' }
  | { kind: 'error'; message: string }
  | { kind: 'ready'; characters: CharacterSummary[] };

export type ServerHealth = { kind: 'loading' } | { kind: 'error'; message: string } | { kind: 'ready'; health: Health };

/** Resultado de la traducción única. Un fallo no deja a la vista el resultado anterior. */
export type Single =
  | { kind: 'idle' }
  | { kind: 'loading' }
  | { kind: 'done'; result: TranslateResult }
  | { kind: 'error'; message: string };

/** Una fila de una comparación: el resultado o el error de esa petición. */
export type CompareRow =
  | { key: string; label: string; status: 'ok'; text: string; intensity: number }
  | { key: string; label: string; status: 'error'; message: string };

/** Una comparación terminada, con la semilla que compartieron todas sus peticiones. */
export interface Comparison {
  kind: 'intensities' | 'characters';
  /** Qué se ha comparado, con los valores de cuando se lanzó. */
  title: string;
  seed: number;
  /** Verdadero si la semilla se eligió al azar porque no había ninguna fijada. */
  random: boolean;
  rows: CompareRow[];
}

export type SeedInput = { kind: 'none' } | { kind: 'ok'; value: number } | { kind: 'invalid' };

/** Entera al azar entre 0 y 2^31 - 1: cabe en cualquier lado y se puede copiar para reproducir. */
function randomSeed(): number {
  return Math.floor(Math.random() * 2 ** 31);
}

/** Bytes del texto en UTF-8, que es lo que mide el límite de la API. */
export function utf8Length(text: string): number {
  return new TextEncoder().encode(text).length;
}

/**
 * El estado de la pantalla de demo: el catálogo, el texto, el personaje, la
 * intensidad, la semilla y los resultados.
 *
 * No es un singleton: la página lo declara en sus `providers`, así que cada
 * visita empieza de cero. La intensidad efectiva es la elegida a mano si la hay
 * y, si no, la del personaje; cambiar de personaje no pisa una elección manual.
 */
@Injectable()
export class DemoService {
  private readonly api = inject(CharacterApiService);

  private singleSub?: Subscription;
  private compareSub?: Subscription;
  private loadSub?: Subscription;

  readonly catalog = signal<Catalog>({ kind: 'loading' });
  readonly health = signal<ServerHealth>({ kind: 'loading' });

  readonly text = signal('');
  readonly characterId = signal<string | null>(null);
  /** La intensidad elegida a mano, o null para usar la del personaje. */
  readonly chosenIntensity = signal<number | null>(null);
  /** Lo que se ha escrito en el campo de la semilla; vacío es «sin semilla». */
  readonly seedText = signal('');

  readonly single = signal<Single>({ kind: 'idle' });
  /** La comparación en curso (`loading`) o la última terminada. */
  readonly comparing = signal<'intensities' | 'characters' | null>(null);
  readonly comparison = signal<Comparison | null>(null);

  readonly characters = computed(() => {
    const c = this.catalog();
    return c.kind === 'ready' ? c.characters : [];
  });

  readonly selected = computed(() => this.characters().find((c) => c.id === this.characterId()) ?? null);

  /** La intensidad que se usará: la elegida a mano o la del personaje. */
  readonly intensity = computed<number | null>(() => this.chosenIntensity() ?? this.selected()?.default_intensity ?? null);

  readonly seed = computed<SeedInput>(() => {
    const raw = this.seedText().trim();
    if (raw === '') return { kind: 'none' };
    if (!/^\d+$/.test(raw)) return { kind: 'invalid' };
    const value = Number(raw);
    return value <= MAX_SEED ? { kind: 'ok', value } : { kind: 'invalid' };
  });

  readonly textBytes = computed(() => utf8Length(this.text()));

  /** Por qué no se puede traducir ahora, o null si se puede. */
  readonly blocker = computed<string | null>(() => {
    if (this.catalog().kind === 'loading') return 'Se están cargando los personajes.';
    if (!this.selected()) return 'Elige un personaje.';
    if (this.text().trim() === '') return 'Escribe un texto para traducir.';
    if (this.textBytes() > MAX_TEXT_BYTES) return `El texto supera ${MAX_TEXT_BYTES.toLocaleString('es-ES')} bytes.`;
    if (this.seed().kind === 'invalid') return 'La semilla debe ser un entero no negativo.';
    return null;
  });

  /** «Traducir» se desactiva mientras se traduce; una comparación en curso se cancela si se vuelve a traducir. */
  readonly canTranslate = computed(() => this.blocker() === null && this.single().kind !== 'loading');
  /** Las comparaciones se pueden relanzar siempre: la nueva cancela la anterior. */
  readonly canCompare = computed(() => this.blocker() === null);

  constructor() {
    inject(DestroyRef).onDestroy(() => {
      this.singleSub?.unsubscribe();
      this.compareSub?.unsubscribe();
      this.loadSub?.unsubscribe();
    });
  }

  /** Carga el catálogo y el estado del servidor; también sirve para reintentar. */
  load(): void {
    this.loadSub?.unsubscribe();
    this.catalog.set({ kind: 'loading' });
    this.health.set({ kind: 'loading' });
    const sub = new Subscription();
    sub.add(
      this.api.list().subscribe({
        next: (list) => {
          const characters = [...list].sort((a, b) => a.id.localeCompare(b.id));
          this.catalog.set({ kind: 'ready', characters });
          // Se elige el primero si todavía no hay ninguno (o el elegido ya no existe).
          if (!characters.some((c) => c.id === this.characterId())) this.characterId.set(characters[0]?.id ?? null);
        },
        error: (err: ApiError) => this.catalog.set({ kind: 'error', message: friendlyMessage(err) }),
      }),
    );
    sub.add(
      this.api.health().subscribe({
        next: (health) => this.health.set({ kind: 'ready', health }),
        error: (err: ApiError) => this.health.set({ kind: 'error', message: friendlyMessage(err) }),
      }),
    );
    this.loadSub = sub;
  }

  chooseCharacter(id: string): void {
    this.characterId.set(id);
  }

  /** Elige una intensidad a mano, o `null` para volver a la del personaje. */
  chooseIntensity(level: number | null): void {
    this.chosenIntensity.set(level);
  }

  setText(text: string): void {
    this.text.set(text);
  }

  setSeed(text: string): void {
    this.seedText.set(text);
  }

  /** La semilla fijada, o undefined si no hay (o no es válida). */
  private fixedSeed(): number | undefined {
    const s = this.seed();
    return s.kind === 'ok' ? s.value : undefined;
  }

  /** Traduce el texto con el personaje, la intensidad y la semilla elegidos. Una traducción nueva cancela la anterior. */
  translate(): void {
    const character = this.selected();
    const intensity = this.intensity();
    if (!this.canTranslate() || !character || intensity === null) return;
    this.singleSub?.unsubscribe();
    this.compareSub?.unsubscribe();
    this.comparing.set(null);
    this.comparison.set(null);
    this.single.set({ kind: 'loading' });
    this.singleSub = this.api.translate({ character: character.id, text: this.text(), intensity, seed: this.fixedSeed() }).subscribe({
      next: (result) => this.single.set({ kind: 'done', result }),
      error: (err: ApiError) => this.single.set({ kind: 'error', message: friendlyMessage(err) }),
    });
  }

  /** Traduce el mismo texto con las intensidades 1 a 5, con la misma semilla. */
  compareIntensities(): void {
    const character = this.selected();
    if (!this.canCompare() || !character) return;
    const requests = [1, 2, 3, 4, 5].map((level) => ({
      key: String(level),
      label: `Intensidad ${level}`,
      character: character.id,
      intensity: level,
    }));
    this.compare('intensities', `Las 5 intensidades de ${character.name}`, requests);
  }

  /** Traduce el mismo texto con cada personaje del catálogo, con la intensidad y la semilla elegidas. */
  compareCharacters(): void {
    const intensity = this.intensity();
    if (!this.canCompare() || intensity === null) return;
    const requests = this.characters().map((c) => ({ key: c.id, label: c.name, character: c.id, intensity }));
    this.compare('characters', `Todos los personajes con intensidad ${intensity}`, requests);
  }

  private compare(kind: Comparison['kind'], title: string, requests: { key: string; label: string; character: string; intensity: number }[]): void {
    this.singleSub?.unsubscribe();
    this.compareSub?.unsubscribe();
    this.single.set({ kind: 'idle' });
    this.comparison.set(null);
    this.comparing.set(kind);

    const fixed = this.fixedSeed();
    const seed = fixed ?? randomSeed();
    const text = this.text();

    // Todas a la vez y cada una con su propio catchError: un fallo se queda en su fila.
    this.compareSub = forkJoin(
      requests.map((r) =>
        this.api.translate({ character: r.character, text, intensity: r.intensity, seed }).pipe(
          map((res): CompareRow => ({ key: r.key, label: r.label, status: 'ok', text: res.text, intensity: res.intensity })),
          catchError((err: ApiError) => of<CompareRow>({ key: r.key, label: r.label, status: 'error', message: friendlyMessage(err) })),
        ),
      ),
    ).subscribe((rows) => {
      this.comparing.set(null);
      this.comparison.set({ kind, title, seed, random: fixed === undefined, rows });
    });
  }
}
