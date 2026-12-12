import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable, catchError, map, throwError } from 'rxjs';
import { toApiError } from './api-error';
import { CharacterDetail, CharacterSummary, CheckResult, Health } from './api.types';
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

  /** El cuerpo se envía tal cual, como texto: el servidor valida el JSON exacto que escribió la persona. */
  private writeHeaders(): HttpHeaders {
    let headers = new HttpHeaders({ 'Content-Type': 'application/json' });
    const token = this.writeToken.token();
    if (token) headers = headers.set('Authorization', `Bearer ${token}`);
    return headers;
  }

  private readonly fail = (err: unknown): Observable<never> => throwError(() => toApiError(err));
}
