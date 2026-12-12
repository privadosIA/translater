# translater

Traductor de textos "al estilo de" personajes y jergas (Chiquito, Eugenio, Yoda...).
Un motor genérico en Go aplica las reglas de un paquete JSON por personaje:
añadir un personaje es añadir un archivo, sin tocar el motor.

## Flujo de trabajo

El proyecto usa [OpenSpec](https://github.com/Fission-AI/OpenSpec). Cada cambio
empieza como una propuesta en `openspec/changes/<nombre>/` (proposal, specs,
design, tasks), se revisa, se implementa y se archiva en `openspec/specs/`.

```sh
npm install -g @fission-ai/openspec@latest
openspec list            # changes en curso
openspec validate --all  # validar propuestas y specs
```

## Hoja de ruta

1. `character-schema`: formato JSON del personaje, validación y catálogo.
2. `transform-engine`: motor de transformación con intensidad 1-5.
3. `http-api-demo`: API HTTP y página web de demostración.
