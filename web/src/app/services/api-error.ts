import { HttpErrorResponse } from '@angular/common/http';
import { Problem } from './api.types';

/**
 * Un fallo al hablar con la API. `kind` distingue «no hubo respuesta» (red) de
 * «el servidor respondió con un error»; no se debe confundir con un paquete
 * inválido, que es un resultado y no un fallo.
 */
export class ApiError extends Error {
  constructor(
    readonly kind: 'network' | 'http',
    readonly status: number,
    readonly code: string,
    message: string,
    readonly details: Problem[] = [],
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

/** Convierte lo que lanza HttpClient en un [ApiError] con el formato de error de la API. */
export function toApiError(err: unknown): ApiError {
  if (err instanceof ApiError) return err;
  if (!(err instanceof HttpErrorResponse)) {
    return new ApiError('network', 0, 'network', 'Error inesperado al hablar con el servidor.');
  }
  if (err.status === 0) {
    return new ApiError('network', 0, 'network', 'No se pudo conectar con el servidor.');
  }
  // Con responseType «text» el cuerpo del error llega como cadena: se intenta leer como JSON.
  let body: unknown = err.error;
  if (typeof body === 'string') {
    try {
      body = JSON.parse(body);
    } catch {
      body = null;
    }
  }
  const info = (body as { error?: { code?: string; message?: string; details?: Problem[] } } | null)?.error;
  if (info && typeof info.code === 'string') {
    return new ApiError('http', err.status, info.code, info.message ?? `Error ${err.status}`, info.details ?? []);
  }
  return new ApiError('http', err.status, 'unknown', `Respuesta inesperada del servidor (HTTP ${err.status}).`);
}

/** Un mensaje para mostrar a la persona que usa la interfaz. */
export function friendlyMessage(error: ApiError): string {
  switch (error.code) {
    case 'network':
      return 'No se pudo conectar con el servidor. Comprueba que está en marcha e inténtalo de nuevo.';
    case 'unauthorized':
      return 'Falta el token de escritura o no es correcto. Introdúcelo en el campo «Token de escritura» de la cabecera.';
    case 'read_only':
      return 'El servidor está en modo solo lectura: no se pueden comprobar ni guardar personajes.';
    case 'no_storage':
      return 'El servidor no tiene una carpeta de personajes configurada, así que no se pueden guardar.';
    case 'invalid_intensity':
      return `Intensidad no válida: ${error.message}`;
    case 'invalid_text':
      return `Texto no válido: ${error.message}`;
    case 'translation_failed':
      return `El personaje no pudo traducir este texto: ${error.message}`;
    case 'precondition_failed':
      return 'El personaje ha cambiado desde que lo abriste: otra persona lo guardó antes que tú.';
    case 'no_override':
      return 'Este personaje no tiene una copia que restaurar.';
    default:
      return error.message;
  }
}
