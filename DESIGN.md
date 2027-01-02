---
name: Centro de Estudiantes Tuc
description: Patio, una interfaz escolar con ilustraciones tucumanas y controles de alto contraste.
colors:
  navy: "#101a38"
  blue: "#193cda"
  cream: "#fff7df"
  sun: "#ffdf39"
  art-ink: "#361731"
  art-orange: "#fa572e"
  art-butter: "#ffe790"
  art-lilac: "#bc9aed"
  art-rose: "#ff89af"
  art-berry: "#cc3261"
  art-paper: "#fff6e8"
  art-peach: "#ffdfc9"
  peach: "#ffdfc9"
  peach-dark: "#351e33"
  butter: "#ffe790"
  butter-dark: "#231523"
  plum: "#361731"
  plum-dark: "#fff6e8"
  page: "#fff6e8"
  page-dark: "#1d121c"
  surface: "#fffcf7"
  surface-dark: "#2b1b29"
  surface-2: "#ffebdd"
  surface-2-dark: "#40283a"
  border: "#dbbfb4"
  border-dark: "#684958"
  input-border: "#896574"
  input-border-dark: "#be94a7"
  text: "#361731"
  text-dark: "#fff6e8"
  muted: "#684655"
  muted-dark: "#e0c2cb"
  primary: "#361731"
  primary-dark: "#ff89af"
  primary-hover: "#77163e"
  primary-hover-dark: "#ffb0ca"
  on-primary: "#fff6e8"
  on-primary-dark: "#361731"
  accent: "#931344"
  accent-dark: "#ff9bbe"
  focus: "#361731"
  focus-dark: "#fff6e8"
  danger: "#9e2023"
  danger-dark: "#ffaca2"
  danger-bg: "#ffe2da"
  danger-bg-dark: "#491f28"
  ok: "#165939"
  ok-dark: "#98e2b5"
  ok-bg: "#e1f4dd"
  ok-bg-dark: "#17372c"
typography:
  display:
    fontFamily: '"Trebuchet MS", "Segoe UI", sans-serif'
    fontSize: "clamp(2.65rem, 5.45vw, 5rem)"
    fontWeight: 700
    lineHeight: 1.1
    letterSpacing: "-0.02em"
  school:
    fontFamily: '"Trebuchet MS", "Segoe UI", sans-serif'
    fontSize: "clamp(1.75rem, 1.25rem + 2vw, 2.875rem)"
    fontWeight: 740
    lineHeight: 1.1
    letterSpacing: "-0.035em"
  headline:
    fontFamily: '"Trebuchet MS", "Segoe UI", sans-serif'
    fontSize: "2rem"
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  title:
    fontFamily: '"Trebuchet MS", "Segoe UI", sans-serif'
    fontSize: "1.25rem"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.01em"
  body:
    fontFamily: '"Trebuchet MS", "Segoe UI", sans-serif'
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.45
  label:
    fontFamily: '"Trebuchet MS", "Segoe UI", sans-serif'
    fontSize: "0.9375rem"
    fontWeight: 700
    lineHeight: 1.45
  eyebrow:
    fontFamily: '"Trebuchet MS", "Segoe UI", sans-serif'
    fontSize: "0.875rem"
    fontWeight: 700
    lineHeight: 1.45
rounded:
  radius: "12px"
  radius-sm: "8px"
spacing:
  sidebar: "15rem"
  panel-gap: "1rem"
  content-gap: "2rem"
components:
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.on-primary}"
    rounded: "{rounded.radius-sm}"
    padding: "0.5rem 1rem"
  button-primary-hover:
    backgroundColor: "{colors.primary-hover}"
  button-secondary:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    rounded: "{rounded.radius-sm}"
    padding: "0.5rem 1rem"
  button-ghost:
    textColor: "{colors.muted}"
    rounded: "{rounded.radius-sm}"
    padding: "0.5rem 1rem"
  input:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    rounded: "{rounded.radius-sm}"
    padding: "0.625rem 0.75rem"
  portal-brand:
    backgroundColor: "{colors.navy}"
    textColor: "{colors.cream}"
    padding: "0.7rem 1.4rem 0.7rem 0.9rem"
  nav-current:
    backgroundColor: "{colors.art-ink}"
    textColor: "{colors.art-butter}"
    rounded: "{rounded.radius-sm}"
    padding: "0.375rem 0.625rem"
  badge-ok:
    backgroundColor: "{colors.ok-bg}"
    textColor: "{colors.ok}"
    padding: "0.125rem 0.5rem"
  auth-card:
    backgroundColor: "{colors.page}"
    rounded: "{rounded.radius}"
    padding: "clamp(1rem, 5vw, 2rem)"
---

# Design System: Centro de Estudiantes Tuc

## Overview

**Creative North Star: "Patio"**

El lapacho, las galerías y la mesa de libros reciben a quien entra. La curva del piso lleva la vista a los accesos ilustrados. La escuela y el rol quedan junto a la firma, fuera del dibujo.

Al abrir una tarea, el dibujo cede lugar a filas fáciles de comparar. El mismo fondo cálido, la tinta ciruela y las instrucciones breves en voseo conectan el portal público, el acceso y las pantallas de gestión.

**Key Characteristics:**
- Firma azul recortada con «Tuc» inclinado sobre amarillo.
- Ilustraciones de colores fijos sobre fondos que cambian con el tema.
- Acciones en negrita, tareas separadas por líneas y estados con texto.

## Colors

Los nombres sin sufijo indican valores fijos o del tema claro. El sufijo -dark identifica el reemplazo en oscuro. La aplicación sigue al sistema salvo elección explícita.

### Primary

Ciruela sobre papel para la acción principal en claro; rosa con texto ciruela en oscuro. Usá on-primary sobre primary, accent en enlaces y focus en contornos de teclado.

### Secondary

Reservá navy, blue, cream y sun para la firma. Los tonos art mantienen el color del dibujo en ambos temas. La página actual también usa el par fijo art-ink y art-butter.

### Neutral

Page sostiene la lectura, surface separa controles y surface-2 agrupa opciones. Peach une cabecera y menú; butter destaca accesos y resúmenes. Usá muted para ayuda, no para indicar un error.

**The Contrast Rule.** Emparejá danger con danger-bg y ok con ok-bg. Escribí el resultado y quitá el tono de error cuando la lista se recupere.

## Typography

Trebuchet MS con respaldo Segoe UI y sans-serif para títulos, texto y controles. Usá la pila Geist Mono Variable con respaldo ui-monospace para códigos, no para títulos. Mantené cifras tabulares.

- Inicio: saludo de 2,65 a 5 rem en escritorio; escuela de 1,45 rem en negrita. En el portal, la escuela toma la escala school.
- Interior: h1 de 2 rem, secciones de 1,25 rem y lectura de 1 rem con interlínea de 1,45. Reservá 0,9375 rem para etiquetas y 0,875 rem para ayuda.

## Layout

Inicio usa menú en todos los anchos. Hasta 46 rem, colocá la escena después del saludo y pasá de cuatro accesos por fila a dos. En gestión, usá barra lateral de 15 rem y contenido de hasta 64 rem. Hasta 60 rem, reemplazá la barra lateral por un menú desplegable y reducí los márgenes laterales del contenido a 1 rem. Las tablas se adaptan al ancho propio, no al de la ventana. En cambio, la lista de movimientos de Caja alinea los importes en una segunda columna desde 48 rem de pantalla.

## Elevation & Depth

Separá paneles con un borde superior y 1,5 rem de espacio. El acceso queda plano sobre durazno. Reservá la sombra de 12 px de desplazamiento y 36 px de desenfoque para confirmaciones. El velo también acompaña al menú móvil.

## Shapes

Usá radios de 8 px en controles y mensajes y de 12 px en el acceso y el diálogo. La firma recortada y la ola pertenecen a la identidad; no las repitas en cada bloque.

## Components

- **Firma:** combiná BrandMark y Wordmark. Mantené «Tuc» a −4° y la boleta de dos colores sobre la urna.
- **Navegación:** indicá la página actual con aria-current, subrayado y borde manteca. El selector de tema usa tres radios: Claro, Oscuro y Sistema.
- **Cabecera y tareas:** usá SchoolPageHeader para contexto, título, descripción y acciones opcionales. TaskList enlaza filas de igual jerarquía con ícono o ilustración y flecha.
- **Botones:** principal lleno, secundario con borde y discreto transparente. Altura mínima habitual de 2,75 rem. Con puntero fino, el principal cambia a primary-hover y los demás a peach. Al presionar, escala de 0,97 en 160 ms salvo movimiento reducido. Deshabilitado: opacidad de 0,65.
- **Campos:** etiqueta visible, alto mínimo de 2,875 rem o 3,25 rem con puntero grueso. Asociá el error al campo y enfocá el primero inválido o el mensaje. El foco usual mide 3 px con separación de 2 px.

Consultá [los valores y ejemplos de integración](design/system.md) y [probá los estados](design/system.html).

## Do's and Don'ts

### Do:
- **Do** dejá que los títulos largos ocupen varias líneas.
- **Do** ofrecé el reintento junto a la lista que falló.

### Don't:
- **Don't** uses el azul de la firma como relleno de la acción principal.
- **Don't** uses nombres de estudiantes, DNI ni códigos reales en ejemplos.
