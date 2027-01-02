# Patio · Centro de Estudiantes Tuc

[Probá los componentes sin conexión](system.html) · [Criterio visual](../DESIGN.md)

En `web/src/styles.css`, la raíz sigue al sistema con `color-scheme: light dark`; la elección explícita fija el esquema. En cada `light-dark()` el primer valor es claro y el segundo oscuro. Conservá por separado la firma, las ilustraciones y los colores de interfaz.

## Signature

| Token | Valor | Uso | Fuente |
| --- | --- | --- | --- |
| `--navy` | `#101a38` | Fondo del recorte y tinta de Tuc | `web/src/styles.css` |
| `--blue` | `#193cda` | Urna del símbolo | `web/src/styles.css` |
| `--cream` | `#fff7df` | Firma y pliegue | `web/src/styles.css` |
| `--sun` | `#ffdf39` | Boleta y fondo de Tuc | `web/src/styles.css` |

## Illustration

| Token | Valor | Uso | Fuente |
| --- | --- | --- | --- |
| `--art-ink` | `#361731` | Contorno y página actual | `web/src/styles.css` |
| `--art-orange` | `#fa572e` | Galería y objetos | `web/src/styles.css` |
| `--art-butter` | `#ffe790` | Sol y texto de página actual | `web/src/styles.css` |
| `--art-lilac` | `#bc9aed` | Montaña y sombras | `web/src/styles.css` |
| `--art-rose` | `#ff89af` | Copa del árbol | `web/src/styles.css` |
| `--art-berry` | `#cc3261` | Banderines y hojas | `web/src/styles.css` |
| `--art-paper` | `#fff6e8` | Arcos y papel | `web/src/styles.css` |
| `--art-peach` | `#ffdfc9` | Flores y suelo | `web/src/styles.css` |

## Interface

| Token | Valor | Uso | Fuente |
| --- | --- | --- | --- |
| `--peach` | `light-dark(var(--art-peach), #351e33)` | Navegación y cabecera | `web/src/styles.css` |
| `--butter` | `light-dark(var(--art-butter), #231523)` | Accesos y resúmenes | `web/src/styles.css` |
| `--plum` | `light-dark(var(--art-ink), var(--art-paper))` | Tinta adaptable | `web/src/styles.css` |
| `--page` | `light-dark(var(--art-paper), #1d121c)` | Lienzo | `web/src/styles.css` |
| `--surface` | `light-dark(#fffcf7, #2b1b29)` | Controles y diálogo | `web/src/styles.css` |
| `--surface-2` | `light-dark(#ffebdd, #40283a)` | Ayuda y selección agrupada | `web/src/styles.css` |
| `--border` | `light-dark(#dbbfb4, #684958)` | Divisores | `web/src/styles.css` |
| `--input-border` | `light-dark(#896574, #be94a7)` | Límite de campo o botón | `web/src/styles.css` |
| `--text` | `var(--plum)` | Lectura | `web/src/styles.css` |
| `--muted` | `light-dark(#684655, #e0c2cb)` | Texto secundario | `web/src/styles.css` |
| `--primary` | `light-dark(var(--art-ink), var(--art-rose))` | Acción o selección | `web/src/styles.css` |
| `--primary-hover` | `light-dark(#77163e, #ffb0ca)` | Acción al pasar el puntero | `web/src/styles.css` |
| `--on-primary` | `light-dark(var(--art-paper), var(--art-ink))` | Texto sobre acción | `web/src/styles.css` |
| `--accent` | `light-dark(#931344, #ff9bbe)` | Enlace y cursor de escritura | `web/src/styles.css` |
| `--focus` | `var(--plum)` | Contorno de teclado | `web/src/styles.css` |
| `--danger` | `light-dark(#9e2023, #ffaca2)` | Error | `web/src/styles.css` |
| `--danger-bg` | `light-dark(#ffe2da, #491f28)` | Fondo de error | `web/src/styles.css` |
| `--ok` | `light-dark(#165939, #98e2b5)` | Confirmación | `web/src/styles.css` |
| `--ok-bg` | `light-dark(#e1f4dd, #17372c)` | Fondo de confirmación | `web/src/styles.css` |

| Token local | Valor de respaldo | Uso | Fuente |
| --- | --- | --- | --- |
| `--course-color` | `var(--muted)` | Muestra decorativa de curso, no texto | `web/src/ranking.css` |

El valor de cada curso pasa por `sanitizeHexColor` en `web/src/screens/Ranking.tsx` y `web/src/screens/PublicRanking.tsx`. No lo sumes a la paleta. Mantené el nombre legible sin la muestra.

## Typography

| Token | Valor | Uso | Fuente |
| --- | --- | --- | --- |
| `--font-sans` | `"Trebuchet MS", "Segoe UI", sans-serif` | Texto y títulos | `web/src/styles.css` |
| `--font-mono` | `"Geist Mono Variable", ui-monospace, "SFMono-Regular", Menlo, monospace` | Códigos y datos mono | `web/src/styles.css` |
| `--size-small` | `0.875rem` | Ayuda y metadatos | `web/src/styles.css` |
| `--size-label` | `0.9375rem` | Etiquetas y botones | `web/src/styles.css` |
| `--size-body` | `1rem` | Lectura | `web/src/styles.css` |
| `--size-section` | `1.25rem` | Secciones | `web/src/styles.css` |

En `web/src/styles.css` usá números tabulares. Cuerpo de 1 rem con interlínea de 1,45; h1 de página 2 rem/1,2 a 700; h2 1,25 rem/1,25 a 700. Escuela del portal: `clamp(1.75rem, 1.25rem + 2vw, 2.875rem)`/1,1 a 740. En `web/src/screens/patio.css` la escuela en Inicio usa 1,45 rem en negrita y el saludo `clamp(2.65rem, 5.45vw, 5rem)`/1,1. La guía usa la pila local sin descargar fuentes.

## Spacing and layout

| Token | Valor | Uso | Fuente |
| --- | --- | --- | --- |
| `--sidebar` | `15rem` | Barra lateral | `web/src/styles.css` |
| `--target` | `2.75rem` | Mínimo interactivo | `web/src/styles.css` |
| `--drawer-width` | `min(18rem, 85dvw, 100dvw - 24px)` | Ancho del menú móvil | `web/src/styles.css` |
| `--edge` | `max(6vw, (100vw - 1300px) / 2)` | Margen de Inicio | `web/src/screens/patio.css` |
| `--edge` | `4vw` | Inicio hasta 60 rem | `web/src/screens/patio.css` |
| `--edge` | `6vw` | Inicio hasta 46 rem | `web/src/screens/patio.css` |

- `web/src/styles.css`: contenido hasta 64 rem, separación de 2 rem y relleno lateral de 2 rem. Hasta 60 rem, menú en barra superior, separación de 1,5 rem y laterales de 1 rem. El portal centra su columna y usa separación de 1,25 rem.
- `web/src/screens/patio.css`: Inicio usa menú incluso en escritorio. Hasta 46 rem bajá la escuela a otra fila (1,25 rem), el saludo a `clamp(2.4rem, 11.7vw, 3.6rem)` y la escena debajo del texto. Los cuatro accesos por fila pasan a dos.
- `web/src/styles.css`: hasta 36 rem compactá las tareas y apilá los filtros del calendario; hasta 30 rem alineá el acceso arriba y apilá estadísticas; en pantalla hasta 24 rem los códigos quedan en una columna. Probá a 360 px, con textos largos y en ambos temas.

## Radius

| Token | Valor | Uso | Fuente |
| --- | --- | --- | --- |
| `--radius` | `12px` | Diálogo y acceso | `web/src/styles.css` |
| `--radius-sm` | `8px` | Controles y mensajes | `web/src/styles.css` |

En `web/src/styles.css`, cada opción segmentada usa 6 px y la insignia 0,375 rem. La firma de acceso y portal usa un recorte poligonal, no un radio.

## Shadows

| Token | Valor | Uso | Fuente |
| --- | --- | --- | --- |
| `--shadow` | `0 12px 36px light-dark(rgb(54 23 49 / 0.16), rgb(0 0 0 / 0.4))` | Confirmación | `web/src/styles.css` |
| `--backdrop` | `rgb(54 23 49 / 0.6)` | Velo modal | `web/src/styles.css` |

En `web/src/styles.css` la sombra es del diálogo `.confirm`. El acceso y los botones quedan planos. El menú y el diálogo usan el velo.

## Motion

| Token | Valor | Uso | Fuente |
| --- | --- | --- | --- |
| `--ease-out` | `cubic-bezier(0.23, 1, 0.32, 1)` | Curva de presión | `web/src/styles.css` |
| `--drawer-backdrop` | `0` | Opacidad inicial del velo | `web/src/styles.css` |

En `web/src/styles.css` el botón presionado escala a 0,97 (160 ms); fondo y borde cambian en 150 ms con `ease`. Sin escalonado. El menú desplaza suavemente solo sin preferencia de reducción. Donde hay línea de tiempo de desplazamiento, el velo varía linealmente de 1 a 0; en los demás casos queda en 1. Movimiento reducido quita la escala y su transición, conserva el color.

## Components

### Firma, cabecera y tareas

Usá `BrandMark` con `Wordmark` de `web/src/components/Page.tsx`. No recolorees la boleta ni endereces «Tuc» (−4°). En Inicio, `web/src/screens/Home.tsx` compone `Schoolyard`, `Wave` e `illustrations` de `web/src/screens/Patio.tsx`. Conservá los accesos que permite el rol. El saludo normal es «¡Hola!»; la vista previa explícita no selecciona eventos del calendario.

`web/src/components/SchoolPageHeader.tsx` pide tres cadenas: contexto, título y descripción. Los hijos opcionales se agrupan como acciones. Incluye `PageTitle` (h1 que recibe foco después de navegar); no dupliques el h1. Usá `useDocumentTitle` para la pestaña.

```tsx
<SchoolPageHeader eyebrow="Centro de estudiantes" title="Calendario"
  description="Revisá las actividades y los avisos del ciclo.">
  <button type="button" className="button button--primary" onClick={openEditor}>
    Agregar actividad
  </button>
</SchoolPageHeader>
```

`TaskList` de `web/src/components/Page.tsx` recibe `tasks: Task[]`. Cada destino es único. El título nombra el enlace; el texto lo describe. Pasá siempre un `IconName`; si hay `illustration` (ReactNode), reemplaza el ícono inicial. Ejemplo de composición con rutas provistas por la pantalla, como en `web/src/screens/PublicSchoolPortal.tsx`:

```tsx
<TaskList tasks={[
  { title: "Caja", text: "Consultá las rendiciones.", icon: "wallet",
    illustration: illustrations.wallet, to: fundPath },
  { title: "Ranking", text: "Revisá los puntos por curso.", icon: "trophy", to: rankingPath },
]} />
```

En `web/src/styles.css` las filas tienen el mismo peso, divisores de 1 px y título subrayado al enfocar o pasar el puntero. La navegación actual usa `aria-current="page"`, tinta fija, amarillo manteca y subrayado. El índice del portal con secciones despeja el fondo de los enlaces. `web/src/components/ThemeSwitch.tsx` agrupa tres radios nativos, no botones independientes.

### Acciones, campos y estados

En `web/src/styles.css` combiná `.button` con `--primary`, `--secondary` o `--ghost` como modificadores de clase. Relleno de 0,5 × 1 rem y separación de 0,5 rem. `.button--small` baja a 2,25 rem de alto mínimo, salvo puntero grueso. `.button--block` ocupa todo el ancho. Usá `disabled` y, durante el envío, `aria-busy`. Foco de 3 px separado 2 px (3 px en accesos de Inicio).

`web/src/components/Form.tsx`: dentro del componente, creá `const errors = useFormErrors()`. En el envío evitá la navegación nativa y validá con `errors.validate({ email: checks.email })`. Ante rechazo del servidor, mostrá el mensaje traducido y llamá a `errors.failed(code)` para enfocar el campo o el aviso.

```tsx
<form {...errors.formProps} onSubmit={submit}>
  <Field {...errors.field("email")} type="email" label="Mail" autoComplete="email" />
  <FormStatus {...errors.statusProps} status={status} />
  <div className="panel__actions">
    <button className="button button--primary" disabled={pending} aria-busy={pending}>
      {pending ? "Enviando…" : "Enviar"}
    </button>
    <button type="button" className="button button--ghost" onClick={cancel}>Cancelar</button>
  </div>
</form>
```

`formProps` incluye `noValidate`. `Field` asocia ayuda y error mediante `aria-describedby`, y marca `aria-invalid`. Alto mínimo de 2,875 rem o 3,25 rem con puntero grueso. Mantené montado `FormStatus` (región cortés y atómica); pasá `null` para vaciarlo, o `{ tone: "error" | "ok" | "info", text: string }`. Diferenciá error de lista vacía:

```tsx
<FormStatus status={failed ? { tone: "error", text: "No pudimos cargar tus cuotas." } : null} />
{failed && <button type="button" className="button button--secondary" onClick={retry}>
  Reintentar cargar tus cuotas
</button>}
```

### Paneles y tablas

En `web/src/styles.css` separá el panel con una línea superior, 1,5 rem de aire y 1 rem entre hijos. Usá `.panel__header` para título y acciones. La tabla tiene cabecera fija; cuando **su contenedor** mide menos de 40 rem se apila. Repetí en `data-label` el encabezado de cada dato. Conservá encabezados semánticos y estados escritos.

```tsx
<section className="panel" aria-labelledby="items">
  <h2 id="items">Materiales</h2>
  <div className="table-wrap">
    <table className="data-table" aria-labelledby="items">
      <thead><tr><th scope="col">Material</th><th scope="col">Cantidad</th></tr></thead>
      <tbody><tr><th scope="row">Afiches</th><td data-label="Cantidad">12</td></tr></tbody>
    </table>
  </div>
</section>
```

En Caja, `web/src/styles.css` reserva `.finance-ledger` para una lista de movimientos, no una tabla. Solo en pantalla, el resumen ocupa una columna y desde 48 rem pasa a `minmax(0, 1fr) fit-content(55%)`, con los importes al final. Usá `--font-mono` a 600 para el saldo y los importes. Agrupá las acciones de cada movimiento en `.panel__actions`.

## Excepciones

- `web/src/components/QrCode.tsx`: módulos negros sobre blanco, incluso en oscuro, con margen de cuatro módulos.
- `web/src/styles.css`: impresión siempre clara. Para recuperación solo se ve `.print-area` sin acciones. Para accesos solo se imprime `.print-sheet` en dos columnas, con línea negra de corte y margen de página de 10 mm. No uses datos ni códigos reales en ejemplos.
- La presentación de campaña no define colores, tipografía ni márgenes para la aplicación.
