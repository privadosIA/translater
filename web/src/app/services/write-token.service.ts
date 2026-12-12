import { Injectable, computed, signal } from '@angular/core';

/**
 * Guarda el token de escritura que la API exige para comprobar y crear
 * personajes. Vive solo en memoria: no se escribe en localStorage, sessionStorage
 * ni cookies, así que se pierde al recargar la página y no queda al alcance de
 * otro script.
 */
@Injectable({ providedIn: 'root' })
export class WriteTokenService {
  private readonly value = signal('');

  readonly token = this.value.asReadonly();
  readonly hasToken = computed(() => this.value().length > 0);

  set(token: string): void {
    this.value.set(token.trim());
  }

  clear(): void {
    this.value.set('');
  }
}
