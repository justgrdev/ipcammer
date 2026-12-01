<p align="center">
  <img src="assets/icon.png" alt="Logotipo de IPCammer: el objetivo de una cámara con un punto rojo de grabación" width="96" height="96">
</p>

<h1 align="center">IPCammer</h1>

<p align="center"><a href="README.md">English</a> · <strong>Español</strong></p>

<p align="center">
  Visor de escritorio para grabadores <strong>Hikvision / Safire</strong> (DVR y NVR) en Windows.<br>
  Importa los QR que exporta Hik-Connect, mira varias cámaras a la vez y revisa las grabaciones, sin necesidad de un móvil Android.
</p>

<p align="center">
  <a href="#inicio-rápido">Inicio rápido</a> ·
  <a href="#uso">Uso</a> ·
  <a href="#cómo-se-conecta-a-cada-equipo">Cómo se conecta</a> ·
  <a href="#solución-de-problemas">Problemas</a> ·
  <a href="#compilar-desde-el-código">Compilar</a>
</p>

> **Estado:** proyecto personal en uso, solo para **Windows 64 bits**. Probado con grabadores Hikvision de la serie DS-72xx; Safire fabrica sobre equipos Hikvision y usa el mismo QR, pero no se ha probado con uno. Otras marcas no están soportadas.

## Qué hace

- **Importa los QR de Hik-Connect / iVMS / Safire**: pegando una captura (Ctrl+V), arrastrando la imagen o pegando el texto. Descifra la dirección, el usuario y la contraseña de cada equipo.
- **Lista de grabadores** guardada en tu PC, con el estado de cada uno: qué funciona (directo, grabaciones) y, si algo falla, por qué.
- **Directo en rejilla** de 1, 4, 9 o 16 canales. Solo se ofrecen los tamaños que tienen sentido para el número de cámaras. La rejilla usa la calidad baja para gastar poco ancho de banda; con doble clic, un canal pasa a pantalla grande en calidad alta.
- **Grabaciones** con una línea de tiempo que marca en verde lo grabado. Se puede acercar con la rueda del ratón hasta 5 minutos, desplazar arrastrando y reproducir con un clic. Hay botones para día anterior/siguiente, grabación anterior/siguiente y ±30 s.
- **Audio** del canal que elijas, si la cámara lo graba.
- **Funciona con equipos a medio configurar**: si un sitio solo tiene abierto el puerto del QR (el del SDK de Hikvision) y no el de vídeo estándar, se conecta igualmente por el SDK.

## Inicio rápido

**Requisitos**

- Windows 10 u 11 de 64 bits.
- Microsoft Edge o Google Chrome. La app se abre como una ventana propia de uno de los dos; si no encuentra ninguno, usa el navegador predeterminado.
- Acceso de red al grabador: en tu red local, o por Internet con sus puertos redirigidos (ver [Cómo se conecta](#cómo-se-conecta-a-cada-equipo)).

**Arranque**

1. Coloca los archivos con esta estructura:

   ```text
   IPCammer/
   ├── ipcammer.exe
   ├── bin/
   │   ├── go2rtc.exe            # obligatorio
   │   ├── hiksdk.exe            # opcional: equipos que solo exponen el puerto del SDK
   │   └── *.dll, HCNetSDKCom/   # SDK de Hikvision, lo usa hiksdk.exe
   └── data/                     # se crea solo
   ```

   `go2rtc.exe` se obtiene de las [publicaciones de go2rtc](https://github.com/AlexxIT/go2rtc/releases) (archivo `go2rtc_win64.zip`; probado con la v1.10.0). Para `hiksdk.exe` y las DLL, ver [Compilar desde el código](#compilar-desde-el-código).

2. Ejecuta `ipcammer.exe`. Se abre una ventana con la interfaz (servida en `http://127.0.0.1:8090`) y una consola con el registro. Al cerrar la consola se detiene la app (y sus procesos auxiliares).

3. Pulsa **Importar QR** y pega la captura del QR. Marca los equipos que quieras y pulsa **Añadir**. Se añaden al instante; después cada uno se comprueba en segundo plano (puertos, usuario, canales) y aparece como «Comprobando…» hasta que está listo.

## Uso

### Directo

| Acción | Cómo |
|---|---|
| Cambiar el tamaño de la rejilla | Iconos de rejilla de la barra superior |
| Ver más canales | Flechas ‹ › (aparecen si hay más canales que huecos) |
| Ver un canal en grande, en calidad alta | Doble clic en el canal, o el botón ⤢ al pasar el ratón |
| Escuchar un canal | Botón de altavoz al pasar el ratón (suena un solo canal a la vez) |
| Pantalla completa | Botón ⤢ a la derecha de la barra |

### Grabaciones

| Acción | Cómo |
|---|---|
| Reproducir desde un momento | Clic en la línea de tiempo. En un hueco sin grabación, salta a la siguiente |
| Acercar / alejar | Rueda del ratón sobre la barra (se centra en el puntero), o los botones de lupa |
| Desplazar la barra | Arrastrar con el ratón, o rueda con Mayús |
| Saber qué hay en un punto | Pasar el ratón: muestra la hora exacta y si está grabado |
| Cambiar de día | ‹ › junto a la fecha, clic en la fecha para elegirla, o **Hoy** |
| Saltar entre grabaciones | ⏮ ⏭ (grabación anterior/siguiente) y −30 s / +30 s |
| Ir a una hora exacta | Caja de hora + **Ir** |

Durante la reproducción la barra sigue sola al cabezal, salvo que acabes de moverla o acercarla tú.

### Línea de comandos

```text
ipcammer.exe                       abre la interfaz en http://127.0.0.1:8090
ipcammer.exe -no-window            arranca sin abrir la ventana
ipcammer.exe -addr 0.0.0.0:8090    accesible desde otros equipos de tu red (ver Seguridad)
```

Si ya hay una instancia abierta, ejecutarla de nuevo solo abre otra ventana hacia la existente.

## Cómo se conecta a cada equipo

Un grabador Hikvision ofrece varios protocolos, cada uno en su puerto. Desde Internet solo llegas a los puertos que se redirigieron en el router de ese sitio, y por eso cada equipo puede comportarse distinto. La app lo comprueba al añadir cada equipo (y con el botón ⟳) y elige sola, por separado para el directo y para las grabaciones:

| Protocolo | Puerto por defecto | Para qué lo usa la app |
|---|---|---|
| **RTSP** (estándar) | 554 | Directo; primera opción también para grabaciones |
| **HTTP / ISAPI** (API de Hikvision) | 80 | Buscar en qué horas hay grabaciones |
| **SDK de Hikvision** (privado) | 8000; es el puerto que viene en el QR | Lo que los anteriores no den: directo, grabaciones o la búsqueda de horas |

En la cabecera de cada equipo verás, por ejemplo, `Directo · RTSP` y `Grabaciones · SDK`: indica por dónde va cada cosa.

```text
navegador ── WebRTC/MSE ──▶ ipcammer.exe ──▶ go2rtc.exe ──RTSP──────────────▶ grabador
                                 │               ▲
                                 │               └── MPEG-TS ── hiksdk.exe ──SDK──▶ grabador
                                 └── ISAPI / búsquedas ─────────────────────────────▶ grabador
```

- **go2rtc** reenvía el vídeo al navegador sin recodificarlo y solo mientras alguien lo mira.
- **hiksdk.exe** habla el SDK y entrega el vídeo a go2rtc. Va como programa aparte para que un fallo del SDK no tumbe la app. Arranca solo cuando algún equipo lo necesita.
- Las grabaciones por RTSP pasan por un intermediario interno que pide al grabador la hora exacta. Sin él, los grabadores Hikvision empiezan por el principio del archivo, que puede ser horas antes.

<details>
<summary><strong>Detalles técnicos</strong></summary>

- **Rutas RTSP:** directo en `/Streaming/Channels/{canal}01` (alta) y `{canal}02` (baja); grabaciones en `/Streaming/tracks/{canal}01?starttime=…&endtime=…`. Los grabadores ignoran ese `starttime` y solo respetan la hora si la orden `PLAY` lleva `Range: clock=…`. go2rtc no envía esa cabecera, así que `rtspproxy.go` la añade junto con las credenciales.
- **SDK:** entrega MPEG-PS; `internal/psmux` lo reempaqueta a MPEG-TS sin recodificar. También alinea las marcas de tiempo cuando una grabación salta un hueco, para que el reproductor no se atasque.
- **Audio:** se reenvía el que traiga el equipo (normalmente G.711). Por RTSP pasa tal cual; por SDK, el G.711 µ-law se convierte a A-law con una tabla fija, porque go2rtc solo entiende A-law.
- **Canales:** por RTSP se prueban del 1 al 32. Por SDK se abre cada canal que declara el grabador y solo se conservan los que entregan imagen, porque un grabador declara también entradas sin cámara.
- **Búsqueda por SDK:** usa `NET_DVR_FindFile_V30`, porque los grabadores antiguos rechazan la V50.
</details>

## Seguridad y privacidad

- **Las contraseñas se guardan cifradas** en `data/cameras.json` con DPAPI de Windows: solo tu usuario de Windows, en este equipo, puede descifrarlas. Si copias la carpeta a otro PC, tendrás que volver a escribirlas.
- **La interfaz no tiene contraseña.** Por defecto solo escucha en `127.0.0.1`, es decir, solo es accesible desde este PC. Con `-addr 0.0.0.0:8090`, cualquiera en tu red podrá ver las cámaras y descifrar los QR que pegue; úsalo solo en redes de confianza.
- **Los QR exportados no protegen las credenciales.** La "contraseña del QR" se cifra con una clave fija igual en todos los equipos, así que quien tenga el QR tiene el usuario y la contraseña. Trátalos como contraseñas.
- Si una contraseña es incorrecta, la comprobación se detiene enseguida, para que el grabador no bloquee la cuenta por intentos fallidos.

## Solución de problemas

<details>
<summary><strong>"Solo responde el puerto 8000 (SDK de Hikvision)…"</strong></summary>

El router de ese sitio solo redirige el puerto del SDK. Comprueba que `bin/hiksdk.exe` y sus DLL están en su sitio: con ellos la app usa el SDK. Sin ellos, la alternativa es redirigir también el 554 (RTSP).
</details>

<details>
<summary><strong>Un canal sale negro o con "Sin imagen"</strong></summary>

- El canal puede no tener cámara conectada. Muchos grabadores muestran entonces una pantalla de "NO VIDEO".
- En pantalla grande, prueba la calidad **Baja**: el navegador puede no decodificar H.265 en calidad alta en equipos antiguos.
- Usa **Reintentar** o el botón ⟳ de la cabecera para volver a comprobar el equipo.
</details>

<details>
<summary><strong>La barra de grabaciones no muestra marcas verdes</strong></summary>

Si el equipo no deja buscar grabaciones (ni por HTTP ni por SDK), la barra no puede saber qué horas están grabadas, pero hacer clic sigue reproduciendo esa hora. En equipos que graban por movimiento, los clips duran segundos: acerca la barra con la rueda para verlos.
</details>

<details>
<summary><strong>"Usuario o contraseña incorrectos" o cuenta bloqueada</strong></summary>

Corrige la contraseña con el lápiz del equipo. Si el grabador bloqueó el usuario por intentos fallidos, espera unos minutos (el tiempo depende del grabador) antes de volver a comprobar.
</details>

## Compilar desde el código

Requisitos: Go 1.27 o superior. El programa principal no necesita el SDK de Hikvision ni un compilador de C.

```powershell
go test ./...
go build -o ipcammer.exe .
```

`cmd/hiksdk` solo se compila con la etiqueta `hiksdk`, así que `go build ./...` y `go vet ./...` funcionan en un clon recién descargado.

### `hiksdk.exe` (opcional)

Necesita el **SDK de Hikvision**, que no se incluye en este repositorio porque tiene licencia propia de Hikvision, y un compilador de C++ (mingw-w64) en el `PATH`.

1. Descarga el *Device Network SDK* para Windows 64 bits desde la web de soporte de Hikvision y descomprímelo; debe contener las carpetas `incEn` y `lib`.
2. Cópialo dentro del envoltorio en Go:

   ```powershell
   .\third_party\go-hikvision-sdk\scripts\vendor-sdk.ps1 -Win64Sdk C:\ruta\al\sdk
   ```

3. Compila:

   ```powershell
   $env:CGO_ENABLED = 1
   go build -tags hiksdk -o bin\hiksdk.exe .\cmd\hiksdk
   ```

4. Copia a `bin\` todos los `*.dll` y la carpeta `HCNetSDKCom` de `lib` del SDK.

### Icono del ejecutable

El icono ya va incrustado: `rsrc_windows_amd64.syso` es un recurso de Windows que `go build` incluye solo. El original está en [`assets/`](assets/) (`icon.png`, `icon.ico`; la versión vectorial es [`web/icon.svg`](web/icon.svg)). Si cambias el icono, regenera el recurso, por ejemplo con [go-winres](https://github.com/tc-hib/go-winres):

```powershell
go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --icon assets/icon.png --product-name IPCammer
```

### Estructura del proyecto

| Ruta | Contenido |
|---|---|
| `main.go`, `api.go`, `video.go` | Arranque, API HTTP local y vídeo |
| `probe.go` | Comprobación de cada equipo: puertos, credenciales, canales, qué funciona por dónde |
| `qr.go`, `hikaes.go` | Decodificación de los QR exportados (AES de 4 rondas de Hikvision) |
| `rtsp.go`, `isapi.go`, `digest.go` | Clientes mínimos de RTSP e ISAPI con autenticación Digest |
| `rtspproxy.go` | Intermediario RTSP que pide la hora exacta en las grabaciones |
| `go2rtc.go`, `sdk.go` | Gestión de los procesos `go2rtc.exe` y `hiksdk.exe` |
| `cmd/hiksdk/` | Auxiliar que habla el SDK de Hikvision |
| `internal/psmux/` | Conversión MPEG-PS → MPEG-TS sin recodificar, con audio G.711 |
| `third_party/go-hikvision-sdk/` | Envoltorio Go del SDK (copia modificada, ver [Licencia](#licencia)) |
| `web/` | Interfaz: HTML, CSS y JavaScript sin frameworks, incrustada en el `.exe` |
| `assets/`, `rsrc_windows_amd64.syso` | Icono de la aplicación y recurso de Windows que lo incrusta en el `.exe` |

## Licencia

El código de IPCammer se publica bajo la licencia **[0BSD](LICENSE)**: puedes usarlo, copiarlo, modificarlo y distribuirlo para cualquier fin, sin obligación de mencionar a los autores.

Esa licencia **no** se aplica al código de terceros, que conserva la suya:

- [go2rtc](https://github.com/AlexxIT/go2rtc) de AlexxIT (MIT): no está en este repositorio; se distribuye aparte como `bin/go2rtc.exe`.
- [go-hikvision-sdk](https://github.com/elyor04/go-hikvision-sdk) de Elyor Tuxtamuratov (MIT): incluido en `third_party/` con un cambio, la búsqueda de grabaciones usa `NET_DVR_FindFile_V30` porque los grabadores antiguos rechazan la V50.
- [gozxing](https://github.com/makiuchi-d/gozxing) (MIT) y los módulos `golang.org/x/*` (BSD-3-Clause), compilados dentro de `ipcammer.exe`.

Los textos completos están en [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md); inclúyelo si distribuyes los ejecutables.

El **SDK de Hikvision** es software propietario de Hikvision. No forma parte de este repositorio ni debe incluirse en ninguna distribución: cada usuario debe descargarlo de Hikvision y aceptar sus condiciones.

## Aviso legal

- IPCammer es un proyecto independiente, sin relación con Hikvision ni con Safire, y sin su respaldo. "Hikvision", "Hik-Connect", "iVMS" y "Safire" son marcas de sus respectivos dueños y aquí solo se usan para indicar con qué equipos es compatible.
- La lectura de los QR exportados se basa en el análisis del formato con fines de interoperabilidad: permite a cada usuario acceder a **sus propios** equipos con las credenciales que ya tiene. No sirve para acceder a equipos ajenos ni elude ninguna protección de los grabadores.
- Úsalo solo con grabadores que te pertenezcan o que tengas autorización para ver. Grabar o mirar cámaras puede estar regulado por las leyes de protección de datos de tu país.
- Se distribuye "tal cual", sin garantías (ver [LICENSE](LICENSE)).
