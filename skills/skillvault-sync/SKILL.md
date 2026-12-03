---
name: skillvault-sync
description: >
  Synchronize, back up, and merge SkillVault SQLite vaults across machines using
  a private Git repository. Trigger: /skillvault-sync, sync skillvault,
  backup skillvault, respaldar skillvault, sincronizar skillvault.
license: Apache-2.0
metadata:
  author: QuantumEdu
  version: "2.0.0"
---

# Sincronizar SkillVault con Git

`skillvault sync git` usa el binario de SkillVault y Git. Lee la configuración de
`skillvault-sync` y el `vault.db` de los respaldos existentes. Usa un repositorio
privado, ya que Git conserva el contenido de las entradas y el historial.

## Configuración

El comando lee `~/.config/skillvault-sync/config.env`. Puedes elegir otro archivo
con `--config <ruta>` o `SKILLVAULT_SYNC_CONFIG`. Las variables de entorno tienen
precedencia sobre los valores del archivo.

```env
SKILLVAULT_SYNC_REPO_URL="https://github.com/OWNER/PRIVATE-BACKUP.git"
SKILLVAULT_SYNC_REPO_DIR="~/.local/share/skillvault-sync/repo"
SKILLVAULT_SYNC_BRANCH="main"
# SKILLVAULT_DB_PATH="~/.skillvault/vault.db"
SKILLVAULT_AUTO_PUSH=true
# SKILLVAULT_MACHINE_NAME="laptop"
# SKILLVAULT_GIT_USER_NAME="Your Name"
# SKILLVAULT_GIT_USER_EMAIL="you@example.com"
```

Si omites la ruta de la base, se usa `$SKILLVAULT_HOME/vault.db` o
`~/.skillvault/vault.db`. Si omites la identidad de Git, se usa la del entorno o
la configuración de Git. Usa SSH o el gestor de credenciales de Git para
autenticarte. `init` puede crear el archivo de configuración si falta.

## Comandos

```bash
# Clonar un repositorio nuevo. Con una URL configurada, puedes omitir --repo.
skillvault sync git init --repo https://github.com/OWNER/PRIVATE-BACKUP.git

# Comparar la bóveda local con el último respaldo descargado
skillvault sync git status

# Descargar cambios del repositorio sin modificar la bóveda
skillvault sync git pull

# Descargar, fusionar, respaldar y publicar
skillvault sync git --note "cierre de sesión"

# Generar el respaldo y catálogo en el clon sin crear un commit ni publicar
skillvault sync git snapshot --no-push

# Preparar y restaurar una base unificada
skillvault sync git unify --out unified.db
skillvault sync git apply --unified unified.db --yes
```

Para comenzar en una máquina nueva, ejecuta `init` y después
`apply --unified <ruta-del-clon>/vault.db --yes`. Puedes crear y rellenar una
bóveda existente con `skillvault setup` y después ejecutar la sincronización
bidireccional.

## Fusión y recuperación

- Para registros identificados por ID, gana el `updated_at` más reciente.
  Los empates conservan la versión local. La unión conserva etiquetas,
  enlaces, historial y referencias de ejecución. Se reconstruye el índice FTS5.
- El repositorio contiene `vault.db`, `data/projects.json`, `data/entries.json`,
  `data/entries/*.md`, el catálogo en `README.md` y los JSON fechados en
  `exports/`. El respaldo incluye los metadatos de artefactos en SQLite.
  El respaldo habitual no incluye los archivos de `objects/`. Usa
  `snapshot --include-objects --no-push` para guardar localmente un
  paquete bajo `SKILLVAULT_HOME/exports` con `vault.db` y `vault.objects.zip`.
  Usa la ruta que imprime el comando para restaurarlos juntos con
  `apply --unified <paquete>/vault.db --objects <paquete>/vault.objects.zip --yes`.
  El ZIP no está cifrado; `--no-push` es obligatorio y no se crea un commit.
  Guarda el paquete en almacenamiento protegido. El clon Git no cambia y los
  objetos no se fusionan con `sync`.
- Antes de modificar una bóveda existente, la sincronización o restauración
  guarda `exports/pre-apply-backup-<fecha>.db` junto a la bóveda. Para restaurarla,
  usa `apply --unified <respaldo> --yes`. Pausa las escrituras de otros clientes
  durante una restauración explícita.
- Si falla la publicación, el commit local se conserva y puedes reintentar.
  Si la rama remota y la local divergen, preserva el clon anterior, crea otro
  clon con `init` y vuelve a sincronizar desde la bóveda activa. El pull exige
  fast-forward y el push conserva el historial de Git.

El script Python anterior sigue disponible durante la transición. Usa el
comando nativo para nuevas sincronizaciones.
