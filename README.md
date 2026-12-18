# Gestión de Empleados

Aplicación de escritorio para administrar fichas de empleados, cargas familiares y documentos, con un portal público temporal donde cada empleado carga sus documentos y actualiza los datos que el administrador habilite.

Panel de administración con **Wails v3 + Angular 22**; portal público con **Go + HTMX + captura de cámara**. Todo vive en un único binario y los datos quedan en el equipo del administrador.

## Qué hace

- **Inicio visual y accionable**: indicadores clicables de la plantilla (fichas completas, empleados al día, faltantes, pendientes por revisar), barras segmentadas de roles, documentos y cargas, cumplimiento por área funcional con acceso directo a Pendientes filtrado y lista **Requieren atención** con los empleados que tienen obligaciones o revisiones pendientes.
- **Respaldos**: crea un `.zip` manual donde elijas con una instantánea consistente de la base y todos los documentos; restaura un respaldo validando hashes, integridad y migraciones, con respaldo de seguridad previo y aplicación al reiniciar; y comprueba integridad de la base y archivos faltantes o huérfanos.
- Ficha completa por empleado: identificación, datos personales, contacto, emergencia y datos laborales.
- **Cédula y pasaporte obligatorios** en el alta/edición manual, con unicidad.
- **Importación inicial desde JSON** con vista previa y una sola carga permitida.
- **Cargas familiares** por empleado (hijos, cónyuge, padre/madre u otros) con edad calculada y documento obligatorio: cédula con anverso y reverso, o acta de nacimiento en un solo archivo (PDF o imagen).
- Los documentos de cargas se pueden subir desde la ficha (el admin los aprueba al instante) o desde el portal (quedan pendientes de revisión del admin).
- **Roles mensuales**: el empleado sube un rol firmado por mes (PDF o imagen) desde el portal; el admin aprueba o rechaza y los aprobados quedan bloqueados e inmutables, disponibles para consulta y descarga del empleado. El admin también puede subir un rol desde la ficha eligiendo el mes: queda aprobado al instante y ese mes queda bloqueado para siempre, sin que nadie (admin o empleado) pueda reemplazarlo.
- **Catálogo de documentos definido en código**: cédula anverso, cédula reverso, pasaporte, foto de perfil y acta de matrimonio (PDF obligatorio si el empleado no es soltero).
- El **empleado los sube desde el portal** con un único selector que permite tomar una foto o elegir un archivo, según lo permita el admin.
- En los documentos del empleado el **admin puede subir o reemplazar un archivo directamente** desde la ficha (queda aprobado al instante y la versión anterior pasa al historial); además ve, descarga, abre los PDF con el visor del sistema y aprueba o rechaza cada documento con motivo. Los documentos de cargas familiares también se pueden adjuntar desde la ficha.
- **Versionado de documentos**: un reemplazo queda en espera y no invalida el documento vigente; al aprobarlo pasa a ser el vigente y el anterior queda en el historial. La ficha solo cuenta la última versión aprobada.
- **Solicitud de actualización**: el admin puede pedir una nueva versión sin invalidar la vigente.
- **Configuración antes de compartir**: qué datos puede editar el empleado. Los documentos y su método de carga están definidos en código y se muestran como referencia informativa.
- Edad, antigüedad y estado de completitud calculados.
- **Enlaces personales por empleado**: cada uno tiene un token fijo y entra en `<URL del túnel>/portal/<token>`; el admin copia, comparte por WhatsApp o regenera cada enlace desde **Compartir**.
- **Portal del empleado con cuatro secciones**: **Datos** (perfil editable), **Archivos** (documentos del empleado), **Cargas** (documentos de cargas familiares) y **Roles** (roles mensuales).
- **Notificaciones persistentes** para admin y empleado: campana, badge y bandeja, con actualización en vivo en el admin y polling en el portal.
- **Vista «Quién debe qué»** en **Pendientes**: por empleado resume lo que debe el empleado (documentos, cargas y rol del mes actual faltantes o rechazados) y lo que está por revisar el admin, con filtros por área, tipo y acceso al portal, y enlaces directos a la ficha.
- **Exportar**: genera una carpeta con fecha dentro del destino elegido, con `datos.xlsx` (hojas Empleados y Cargas; Empleados incluye enlaces a las carpetas de documentos, cargas y roles de cada empleado) y una carpeta por empleado con sus documentos vigentes e historial, documentos de cargas y roles aprobados, con nombres canónicos (`cedula_front_vigente.jpg`, `cedula_anverso_vigente.jpg`, `rol_2026-03.pdf`). No incluye enlaces de acceso, notificaciones ni auditoría.
- **Acceso al portal sin usuario ni contraseña**: cada empleado entra con su enlace personal (`<URL del túnel>/portal/<token>`).
- La URL base la crea el túnel (rápida o nombrada). Con **túnel nombrado** la URL es fija y los enlaces completos se pueden guardar; con enlace rápido la base cambia en cada sesión aunque el token de cada empleado se conserva.
- El túnel de Cloudflare se crea solo al pulsar **Generar enlace** y se destruye al **Dejar de compartir**.
- Al cerrar la aplicación se deja de compartir automáticamente.
- **Actualizaciones con Wails**: el botón **Actualizaciones** de la barra lateral abre la ventana integrada, que comprueba GitHub Releases, verifica el SHA-256, descarga e instala.

## Requisitos

- Go 1.26+
- Node.js 20+ y npm
- Wails CLI v3
- `cloudflared` en el `PATH` (la instalación la hace el usuario por su cuenta; la app solo lo detecta y muestra instrucciones)
- WebKitGTK/GTK en Linux

```bash
wails3 doctor
cloudflared --version
```

## Arrancar

```bash
cd gestion-empleados

wails3 task dev      # desarrollo con hot reload
wails3 task build    # binario de producción
./bin/gestion-empleados
```

`wails3 task dev` usa `~/.config/gestion-empleados-dev` para los datos de desarrollo y no toca la base de la app instalada. Se puede cambiar con la variable `GESTION_EMPLEADOS_DATA_DIR`.

## Flujo de uso

1. **Empleados → Importar fichas**: selecciona el `.json` generado con la plantilla.
2. Revisa la vista previa: empleados, cargas, usuarios propuestos, errores y advertencias.
3. Confirma la importación. Solo se permite **una vez**; después el botón queda bloqueado.
4. Completa el **número de pasaporte** de cada ficha si el archivo no lo traía.
5. **Compartir → Configuración del portal**: marca los datos editables y revisa la lista informativa de documentos que administra la app.
6. **Generar enlace** crea la URL padre del túnel. En la ficha de cada empleado, el botón **Portal** abre el modal para copiar, compartir por WhatsApp o regenerar su enlace personal (`<URL>/portal/<token>`); si no estás compartiendo, el modal pide compartir primero. **Regenerar** invalida el enlace anterior y cierra la sesión abierta de ese empleado.
7. Cada empleado abre su enlace personal, revisa **Datos**, sube sus documentos en **Archivos** y toma foto de su cédula anverso/reverso, pasaporte y perfil. Si el admin ya tiene los archivos, puede subirlos directamente desde **Documentos** en la ficha sin entrar al portal.
8. El admin revisa cada versión pendiente en la ficha: **Aprobar / Rechazar** con motivo. Aprobar la promueve a vigente; la anterior pasa al historial. Lo que sube el admin directamente queda aprobado al instante, reemplaza la versión vigente (que pasa al historial) y descarta intentos pendientes o rechazados del mismo documento.
9. **Dejar de compartir** cierra el túnel y todas las sesiones. Los enlaces personales dejan de funcionar hasta que vuelvas a compartir; con túnel nombrado el mismo enlace guardado vuelve a servir.

El enlace lo sirve Cloudflare. En **Compartir → Túnel de Cloudflare** se elige entre:

- **Enlace rápido**: URL aleatoria `*.trycloudflare.com` sin cuenta, como antes.
- **Túnel nombrado**: URL fija con dominio propio. Se pega el token del túnel (Cloudflare Zero Trust → Networks → Tunnels) y la URL pública. En Cloudflare hay que añadir una ruta **Published application** (antes «Public Hostname») apuntando a `http://127.0.0.1:8787`. La URL pública solo sirve para mostrar el enlace y comprobar la conexión; no modifica Cloudflare. El token se guarda en `data.db` y no se vuelve a mostrar en la interfaz. El botón **Probar conexión** arranca el túnel unos instantes y comprueba que la URL llega al portal.

La interfaz indica siempre con qué modo se está compartiendo (Enlace rápido o Túnel nombrado), tanto al conectar como mientras el enlace está activo.

El botón **Generar enlace** se deshabilita hasta que `cloudflared` esté disponible.

## Actualizaciones

La versión de la aplicación se define una sola vez en `build/config.yml` (`info.version`). `appVersion()` la lee en tiempo de compilación mediante `go:embed` y es la única fuente de verdad; `UpdaterService` no guarda ni duplica la versión y el frontend no la define.

El updater usa el provider `github` de Wails contra los releases de `Pacho-Chris/gestion-empleados` y la ventana integrada de Wails:

- El botón **Actualizaciones** de la barra lateral abre la ventana integrada, que gestiona comprobación, descarga, verificación, instalación, omitir versión y reinicio.
- La descarga se verifica con SHA-256 contra el asset `SHA256SUMS` publicado en el release (`ChecksumAsset: "SHA256SUMS"`).
- Artefactos publicados: `gestion-empleados-windows-amd64.exe` (binario actualizable), `gestion-empleados-windows-amd64-installer.exe` (instalador NSIS para la primera instalación en Windows) y `gestion-empleados-linux-amd64.AppImage`.
- El frontend no define ni muestra versiones; la versión actual se toma de `build/config.yml` y se pasa a Wails.

### Publicar una versión

1. Actualizar `version` en `build/config.yml`.
2. Integrar los cambios en `develop` y pasar el PR a `main`.
3. Crear y subir el tag sobre `main`: `v0.1.0`.
4. El workflow `Release` sincroniza los assets de build, compila Windows/Linux, genera `SHA256SUMS` y publica el GitHub Release.

Los tags se crean siempre sobre `main`. Las ramas `main` y `develop` están protegidas: se trabaja en ramas hijas de `develop` y se integra con pull requests.

### Icono y empaquetado

- Las fuentes SVG de la marca viven en `build/brand/` y `./build/brand/generate-assets.sh` regenera el icono de la app, los `.ico`/`.icns`, los favicons, los gráficos del instalador NSIS y el fondo del DMG.
- En Windows el instalador NSIS usa español, gráficos de marca y metadatos sincronizados desde `build/config.yml`.
- En Linux solo se empaqueta AppImage (`wails3 task linux:package`).

## Licencia

Este proyecto se distribuye bajo licencia [MIT](LICENSE).

## Importación de fichas (JSON)

La carga inicial acepta **JSON** y es global y única: si hay errores no se escribe nada y se puede corregir el archivo y reintentar.

El documento completo está en `frontend/public/plantilla-empleados.json` y se puede descargar desde el modal con **Descargar plantilla JSON**. Estructura mínima:

```json
{
  "schemaVersion": 1,
  "employees": [
    {
      "identification": "1234567890",
      "fullName": "PEREZ GOMEZ JUAN CARLOS",
      "birthDate": "1990-05-17",
      "workEmail": "jperez@example.com",
      "dependents": [
        {
          "fullName": "PEREZ GOMEZ ANA SOFIA",
          "relationship": "Hijo/a",
          "birthDate": "2016-08-09",
          "declaredAge": 9
        }
      ]
    }
  ]
}
```

Reglas del formato:

- `schemaVersion` debe ser `1`; también se acepta un array de empleados en la raíz.
- `identification` y `fullName` son obligatorios. El resto puede ser `null` o faltar.
- Fechas en ISO `YYYY-MM-DD` (también se toleran `D/M/YYYY` y `D-M-YYYY`).
- Cédulas, pasaportes y teléfonos van como **string** para conservar ceros a la izquierda.
- `relationship` usa `Hijo/a`, `Cónyuge/Pareja`, `Padre/Madre` u `Otro`.
- Cargas familiares en `dependents[]`, sin límite de hijos.
- Un campo desconocido o una cédula duplicada produce un error por empleado en la vista previa.
- `employmentStatus` distinto de `ACTIVO` deja la ficha visible pero deshabilita el acceso al portal.
- Usuario (identificador interno) derivado del mail empresarial (o personal, o el nombre). Cada empleado recibe además un token fijo de acceso al portal.

### Generar el JSON con una IA

El modal incluye **Copiar prompt para IA**: copia un prompt con una verificación previa, el esquema, una ayuda de mapeo para tablas con encabezados similares y las reglas de validación. Si la IA no puede identificar la cédula, los nombres o el mapeo de una columna, debe preguntar antes de generar el JSON. El texto vive en `frontend/public/prompt-importacion.txt`.

> **Privacidad:** el archivo contiene cédulas, direcciones y contactos. Usa una IA local o aprobada por la empresa. Si usas una IA en la nube, elimina columnas innecesarias y evita pegar datos reales de más. La app valida y muestra una vista previa antes de escribir nada, pero la revisión final siempre es responsabilidad del administrador.

## Catálogo de documentos

Definido en `internal/model/catalog.go`:

| Documento | Obligatorio | Captura |
|---|---|---|
| Cédula — anverso | sí | cámara o archivo escaneado (PDF/JPG/PNG/WebP, 15 MB) |
| Cédula — reverso | sí | cámara o archivo escaneado (PDF/JPG/PNG/WebP, 15 MB) |
| Pasaporte | sí | cámara o archivo escaneado (PDF/JPG/PNG/WebP, 15 MB) |
| Foto de perfil | sí | solo cámara en el momento (no permite archivo) |
| Acta de matrimonio | si no es soltero | solo archivo PDF (15 MB) |
| Curriculum vitae (CV) | sí | solo archivo PDF (15 MB) |
| Planilla de luz (servicio básico) | sí | solo archivo PDF (15 MB) |

- Agregar un documento nuevo es **una entrada más** en el catálogo: la ficha, el portal y la validación del backend se generan desde ahí.
- Cada categoría tiene **una versión vigente** y, como máximo, **una versión pendiente**. Subir un reemplazo desde el portal no toca la vigente: queda en revisión. El admin también puede subir o reemplazar un documento desde la ficha: se valida contra el catálogo y queda vigente y aprobado al instante.
- Al aprobar la pendiente, pasa a vigente y la anterior se conserva en el **historial**. La ficha solo cuenta la última aprobada.
- Rechazar una pendiente no invalida la vigente; el empleado ve el motivo y puede volver a intentarlo. Se conserva solo el último rechazo.
- El admin puede consultar el historial de versiones aprobadas por documento y descargar cualquiera; el empleado no accede a versiones anteriores.
- Estados de revisión: `pending` → `approved` / `rejected` (con motivo visible para el empleado).
- Los documentos obligatorios no se pueden ocultar desde la configuración; el acta de matrimonio se exige automáticamente a los empleados que no tienen estado civil de soltero/a y se omite para quienes sí son solteros/as.
- El empleado ve el estado de sus documentos, pero no puede descargarlos; solo el admin accede a las imágenes y PDFs.
- Límite: imágenes 6 MB (reducidas a 1600 px JPEG en el navegador); PDF 15 MB. En cédula y pasaporte se acepta tanto foto como archivo escaneado (PDF o imagen) hasta 15 MB.
- Los documentos y su método de carga están definidos en código; **Configuración del portal** solo los muestra de forma informativa (ya no permite ocultarlos ni cambiar su método). Cédula y pasaporte usan un selector que permite cámara o archivos; la foto de perfil usa la **cámara nativa del teléfono** (`capture="user"`); el acta de matrimonio, el CV y la planilla de luz usan “Solo archivo (PDF)” fijo.
- Las imágenes se abren en un visor dentro de la ficha; los PDF se abren con el visor predeterminado del sistema.
- El selector de archivo usa el diálogo nativo del dispositivo, que permite **cámara o archivos**; si el documento está en modo “Solo cámara”, el input abre directamente la cámara en móvil.

## Qué puede editar el empleado

Configurable en **Compartir → Configuración del portal**. Por defecto:

- Mail personal, celular, teléfono casa, dirección, ciudad, estado civil, profesión, nivel de educación, contacto y número de emergencia.

Solo lectura siempre: nombres, cédula, pasaporte, nacimiento, género, nacionalidad, ingreso, cargo, área, jefe y estatus. Notas internas y CONADIS nunca se muestran en el portal.

- Los cambios de contacto se aplican al instante y quedan en auditoría.
- El backend valida la política: aunque se manipule el HTML, un campo no habilitado se ignora.

## Notificaciones

- **Admin**: recibe avisos cuando un empleado sube/reemplaza un documento o actualiza sus datos. Se muestran en el ítem **Notificaciones** del rail, con badge de no leídas.
- **Empleado**: recibe avisos cuando el admin aprueba o rechaza una versión (con el motivo del rechazo) o solicita actualizar un documento. Se muestran en la campana del portal.
- El admin se actualiza en vivo por Wails; el portal refresca el contador cada 30 s.
- Las notificaciones se guardan en SQLite, sobreviven al cierre y se marcan leídas manualmente o con “Marcar todas”.
- Eventos repetidos sin leer se agrupan para no llenar la bandeja; las leídas con más de 90 días se limpian al arrancar.
- La tabla se agrega de forma aditiva: **no se recrea la base ni se pierden datos**.

## Cómo se guardan los datos

En Linux:

```
~/.config/gestion-empleados/
├── data.db                  # SQLite: empleados, cargas, documentos, política, sesiones, auditoría
├── data.db.bak-*            # copias automáticas antes de aplicar migraciones (se conservan las 3 últimas)
├── backups/                 # copias de seguridad previas a una restauración
├── startup.log              # errores fatales de arranque, si ocurren
├── cloudflared-quick.yml    # configuración aislada del quick tunnel
└── uploads/
    └── <userID>/            # documentos con nombre aleatorio
```

En macOS y Windows se usa el directorio de configuración del usuario del sistema. Para respaldar usa **Respaldos → Crear respaldo**; si prefieres copiar la carpeta manualmente, hazlo con la app cerrada.

Al arrancar por primera vez, si existe la carpeta antigua `hipertronics-usuarios`, la app la renombra a `gestion-empleados` conservando fichas, cargas y política. Si el renombrado falla, sigue usando la antigua para no perder datos.

### Esquema y migraciones

El historial de cambios del esquema vive en la tabla `schema_migrations` (`version`, `name`, `applied_at`). Al arrancar la app se aplican solo las migraciones pendientes, en orden y dentro de una transacción; cada migración queda registrada al terminar.

- Las migraciones ya publicadas no se editan ni se reordenan: cualquier cambio de columnas, índices o datos se añade como una migración nueva.
- Antes de aplicar migraciones pendientes sobre una base existente se crea una copia consistente `data.db.bak-AAAAMMDD-HHMMSS` y se conservan las 3 últimas.
- Si la base tiene migraciones más nuevas que las que conoce la app, si el nombre registrado no coincide o si contiene tablas sin la tabla `schema_migrations`, la app **no modifica nada** y muestra el error. Las bases antiguas o de prueba sin migraciones deben eliminarse manualmente.

## Respaldos y restauración

- **Crear respaldo**: abre el diálogo para elegir dónde guardar el `.zip`. Incluye `manifest.json` (formato, versión de la app, fecha, conteos y SHA-256 de cada archivo), `data.db` generado con `VACUUM INTO` y todo `uploads/`.
- **Restaurar respaldo**: selecciona un `.zip` y muéstralo en un modal con el resumen y advertencias antes de confirmar. Se validan rutas seguras, hashes, `PRAGMA integrity_check` y que las migraciones no sean más nuevas que la app. Después se guarda una copia de seguridad de los datos actuales en `backups/seguridad-pre-restauracion-AAAAMMDD-HHMMSS.zip`, se prepara la restauración y la app se cierra para aplicarla en el siguiente arranque antes de abrir SQLite.
- **Comprobar integridad**: verifica la base de datos viva y compara los archivos referenciados con los presentes en `uploads/`, informando faltantes y huérfanos sin eliminar ni modificar nada.
- Los respaldos son manuales: no hay copias automáticas programadas además de las de migraciones y de la previa a restaurar.

## Seguridad

- Acceso al portal por **token personal fijo** de 128 bits (32 caracteres hex). Se guarda su hash SHA-256 para resolver el enlace y una copia en texto plano para mostrarlo y compartirlo desde la ficha. **Quien acceda a `data.db` accede a esos tokens**; la carpeta de datos se crea con permisos `0700`.
- Regenerar el token invalida el enlace anterior y cierra las sesiones del empleado; un empleado deshabilitado no puede entrar por su enlace.
- El enlace personal solo resuelve mientras se comparte. Un token inválido recibe una página genérica sin revelar si el empleado existe.
- Tokens de sesión guardados como hash SHA-256.
- Cookies `HttpOnly`, `SameSite=Lax` y `Secure` bajo HTTPS.
- CSRF en perfil, documentos, cargas, roles y logout.
- Validación real de imágenes (JPEG/PNG/WebP) y límite de 6 MB.
- Los documentos de identidad no se sirven por el portal y no aparecen en la lista del empleado.
- El portal escucha solo en `127.0.0.1`; la única entrada pública es cloudflared.
- Al dejar de compartir se borran todas las sesiones.
- En Linux, cloudflared muere con la app (Pdeathsig) para no dejar túneles huérfanos.
- Se usa una configuración de cloudflared aislada para no heredar túneles con nombre.
- En túneles nombrados el token se pasa por la variable de entorno `TUNNEL_TOKEN`, no en los argumentos del proceso.
- El enlace se da por válido solo cuando `https://…/__health` responde `ok` desde este portal.

## Notas sobre Cloudflare y cámara

- **Enlace rápido**: `*.trycloudflare.com`, sin cuenta; la URL cambia cada vez que se comparte.
- **Túnel nombrado**: URL fija con dominio propio; requiere cuenta de Cloudflare, dominio y crear el túnel en Zero Trust. El túnel sigue existiendo solo mientras se comparte.
- Cloudflare puede tardar desde unos segundos hasta un par de minutos en publicar la URL.
- La cámara del navegador requiere un contexto seguro: los enlaces de Cloudflare son HTTPS y `127.0.0.1` también se considera seguro.

## Estructura

```
gestion-empleados/
├── main.go                     # arranque y wiring de servicios Wails y portal
├── version.go                  # lee la versión única desde build/config.yml
├── internal/
│   ├── app/                    # resolución del directorio de datos (con override para dev)
│   ├── auth/                   # tokens de sesión y tokens personales del portal
│   ├── backup/                 # creación, validación y restauración de respaldos .zip
│   ├── importer/               # parseo y validación del JSON (sin DB)
│   ├── model/                  # tipos compartidos + catálogo de documentos y campos
│   ├── notify/                 # textos y creación de notificaciones
│   ├── portal/                 # servidor HTTP, handlers por área, vistas, plantillas y HTMX
│   ├── service/                # servicios Wails por dominio (user, file, import, export, dashboard, backup, settings, share, tunnel, updater)
│   ├── storage/                # guardado de documentos
│   ├── store/                  # SQLite, migraciones, integridad y consultas por dominio
│   └── tunnel/                 # cloudflared, detección, túneles y verificación
├── frontend/src/app/
│   ├── pages/dashboard/        # panel inicial accionable, cumplimiento por área y atención requerida
│   ├── pages/users/            # listado e importador JSON
│   ├── pages/user-detail/      # ficha, documentos, cargas y enlace del portal
│   ├── pages/share/            # configuración del portal, túnel y URL base
│   ├── pages/pending/          # vista «quién debe qué»
│   ├── pages/notifications/    # bandeja del admin
│   ├── pages/backups/          # crear/restaurar respaldos y comprobar integridad
│   └── components/
│       └── user-form/          # alta y edición de fichas
├── .github/workflows/          # CI y publicación de releases
└── build/                      # iconos y empaquetado
```

## Tests

```bash
go test . ./internal/...
cd frontend && npx ng test --watch=false
cd frontend && npx ng build
```

Se prueba: importación única con JSON, cédula/pasaporte obligatorios, cargas familiares, duplicados, fechas inválidas, campos desconocidos, política del portal, actualización de perfil permitida/ignorada, captura con validación de imagen y CSRF, acceso por enlace personal (válido, inválido, deshabilitado o sin compartir), regeneración de token con cierre de sesiones, versionado de documentos (pendiente, vigente, historial, rechazo y solicitud de actualización), ocultamiento de documentos al empleado, notificaciones (creación, dedupe, lecturas, aislamiento por usuario), migraciones incrementales (registro, copia previa, retención y rechazo de bases sin migraciones o con migraciones futuras), respaldos (creación, inspección, alteración, path traversal, migraciones futuras, restauración, respaldo de seguridad e integridad con faltantes/huérfanos) y panel Inicio (métricas, cumplimiento por área, orden y límite de la lista de atención requerida).

Prueba manual recomendada: abrir el enlace personal del empleado desde el móvil, capturar los cuatro documentos, aprobar/rechazar desde la ficha y comprobar que el empleado no puede descargarlos.

## Limitaciones actuales

- La importación inicial es global y única; para rehacerla hay que borrar la base de datos.
- Sin autenticación adicional: quien tenga el enlace personal entra como ese empleado; si se filtra, hay que regenerarlo desde la ficha.
- Sin cifrado de la base de datos local ni de las imágenes de identidad.
- Los respaldos son manuales; no hay copia automática programada.
- Sin modo headless 24/7.
- El portal requiere HTMX y JavaScript local para la cámara.
