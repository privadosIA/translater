// Tipos de la API HTTP (ver docs/api.md). Se escriben a mano a partir de ese documento.

/** Lo que se lista de cada personaje. */
export interface CharacterSummary {
  id: string;
  name: string;
  description: string;
  default_intensity: number;
  tags: string[];
}

/** Número de elementos de cada bloque de un personaje. */
export interface BlockCounts {
  direct_map: number;
  wildcards: number;
  regex_rules: number;
  /** Suma de prefix, middle y suffix. */
  injectors: number;
}

/** La ficha completa de un personaje. */
export interface CharacterDetail extends CharacterSummary {
  avatar: string;
  sources: string[];
  preserve_case: boolean;
  blocks: BlockCounts;
}

/** Un error de validación localizado en un campo del paquete. */
export interface Problem {
  file: string;
  /** Ruta del campo (p. ej. `regex_rules[2].pattern`); vacía si el error no es de un campo. */
  path?: string;
  message: string;
}

/** Resultado de comprobar un JSON: válido, o con la lista completa de errores. */
export interface CheckResult {
  valid: boolean;
  errors: Problem[];
}

/** Estado del servidor y de si se puede escribir. */
export interface Health {
  status: string;
  characters: number;
  writes_enabled: boolean;
  can_create: boolean;
}
