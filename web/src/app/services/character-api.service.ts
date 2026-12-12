import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, catchError, map, throwError } from 'rxjs';
import { toApiError } from './api-error';
import {
  CharacterDetail,
  CharacterPackage,
  CharacterSummary,
  CheckResult,
  Health,
  SavedCharacter,
  TranslateRequest,
  TranslateResult,
} from './api.types';
import { WriteTokenService } from './write-token.service';

const BASE = '/api';

/**
 * Acceso a la API HTTP. Es el único sitio que conoce las rutas: si la API
 * cambia, solo cambian este servicio y sus tipos. Los fallos se emiten como
 * [ApiError]; un paquete inválido al comprobar NO es un fallo, es un resultado.
 */
@Injectable({ providedIn: 'root' })
export class CharacterApiService {
  private readonly http = inject(HttpClient);
  private readonly writeToken = inject(WriteTokenService);

  health(): Observable<Health> {
    return this.http.get<Health>(`${BASE}/health`).pipe(catchError(this.fail));
  }

  list(): Observable<CharacterSummary[]> {
    return this.http.get<{ characters: CharacterSummary[] }>(`${BASE}/characters`).pipe(
      map((r) => r.characters),
      catchError(this.fail),
    );
  }

  get(id: string): Observable<CharacterDetail> {
    return this.http.get<CharacterDetail>(`${BASE}/characters/${encodeURIComponent(id)}`).pipe(catchError(this.fail));
  }

  /** Valida un JSON sin guardarlo. Necesita el token de escritura. */
  check(json: string): Observable<CheckResult> {
    return this.http
      .post<{ valid: boolean; errors?: CheckResult['errors'] }>(`${BASE}/characters/check`, json, {
        headers: this.writeHeaders(),
      })
      .pipe(
        map((r) => ({ valid: r.valid, errors: r.errors ?? [] })),
        catchError(this.fail),
      );
  }

  /** Crea un personaje a partir de su JSON. Necesita el token de escritura. */
  create(json: string): Observable<CharacterDetail> {
    return this.http
      .post<CharacterDetail>(`${BASE}/characters`, json, { headers: this.writeHeaders() })
      .pipe(catchError(this.fail));
  }

  /** El JSON exacto del paquete en vigor de un personaje y su huella. No necesita token. */
  package(id: string): Observable<CharacterPackage> {
    return this.http
      .get(`${BASE}/characters/${encodeURIComponent(id)}/package`, { observe: 'response', responseType: 'text' })
      .pipe(
        map((r) => ({ json: r.body ?? '', etag: r.headers.get('ETag') ?? '' })),
        catchError(this.fail),
      );
  }

  /**
   * Sustituye un personaje por su JSON. Con `ifMatch` (la huella con la que se
   * cargó), el servidor rechaza con 412 si el personaje ha cambiado desde
   * entonces; sin ella, gana la última escritura. Necesita el token de escritura.
   */
  update(id: string, json: string, ifMatch?: string): Observable<SavedCharacter> {
    let headers = this.writeHeaders();
    if (ifMatch) headers = headers.set('If-Match', ifMatch);
    return this.http
      .put<CharacterDetail>(`${BASE}/characters/${encodeURIComponent(id)}`, json, { headers, observe: 'response' })
      .pipe(
        map((r) => ({ detail: r.body as CharacterDetail, etag: r.headers.get('ETag') ?? '' })),
        catchError(this.fail),
      );
  }

  /** Borra la copia de un personaje modificado y lo devuelve a su versión de serie. Necesita el token de escritura. */
  restore(id: string): Observable<void> {
    return this.http
      .delete<void>(`${BASE}/characters/${encodeURIComponent(id)}/override`, { headers: this.authHeaders() })
      .pipe(catchError(this.fail));
  }

  /**
   * Traduce un texto con un personaje. No necesita token. Solo se envían los
   * campos que se dan: sin `seed`, la petición no la lleva y el servidor elige
   * un resultado distinto cada vez.
   */
  translate(request: TranslateRequest): Observable<TranslateResult> {
    const body: TranslateRequest = { character: request.character, text: request.text };
    if (request.intensity !== undefined) body.intensity = request.intensity;
    if (request.seed !== undefined) body.seed = request.seed;
    return this.http.post<TranslateResult>(`${BASE}/translate`, body).pipe(catchError(this.fail));
  }

  /** El cuerpo se envía tal cual, como texto: el servidor valida el JSON exacto que escribió la persona. */
  private writeHeaders(): HttpHeaders {
    return this.authHeaders().set('Content-Type', 'application/json');
  }

  /** Solo la cabecera del token, para las peticiones de escritura sin cuerpo. */
  private authHeaders(): HttpHeaders {
    const token = this.writeToken.token();
    return token ? new HttpHeaders({ Authorization: `Bearer ${token}` }) : new HttpHeaders();
  }

  private readonly fail = (err: unknown): Observable<never> => throwError(() => toApiError(err));
}
