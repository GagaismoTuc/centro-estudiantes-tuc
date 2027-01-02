// Spanish messages for every `error` code in openapi/openapi.yaml. The UI never shows raw codes.

const GENERIC = "Algo salió mal de nuestro lado. Probá de nuevo en un rato.";

const messages: Record<string, string> = {
  recipient_required: "Escribí el destinatario.",
  recipient_too_long: "El destinatario no puede superar los 200 caracteres.",
  subject_required: "Escribí el asunto.",
  subject_too_long: "El asunto no puede superar los 200 caracteres.",
  field_too_long: "El campo no puede superar los 2000 caracteres.",
  note_template_repeats: "Las notas no admiten filas ni párrafos repetibles. Quitá las marcas como {{#lista}} y {{/lista}}, conservá los campos como {{nombre}} y volvé a subir el archivo.",
  pdf_unavailable: "No pudimos generar el PDF. Prob\u00e1 de nuevo en unos minutos.",
  invalid_credentials: "El mail o la contraseña no coinciden.",
  too_many_attempts: "Hiciste demasiados intentos. Esperá unos 15 minutos y probá de nuevo.",
  bad_request: "No pudimos procesar el pedido. Revisá los datos e intentá otra vez.",
  unauthenticated: "Tu sesión terminó. Ingresá de nuevo.",
  forbidden: "No tenés permiso para hacer esto.",
  mfa_required: "Primero completá la verificación en dos pasos.",
  invalid_email: "Revisá el mail: no parece válido.",
  weak_password: "La contraseña tiene que tener entre 10 y 128 caracteres.",
  same_password: "La contraseña nueva tiene que ser distinta de la actual.",
  invalid_code: "El código no es válido.",
  email_in_use: "Ya hay una cuenta con ese mail. Ingresá con ella y después canjeá el código.",
  already_member: "Ya sos parte de esa escuela. No hace falta canjear este código.",
  invalid_token: "El enlace no es válido o ya venció. Pedí uno nuevo.",
  already_enrolled: "La verificación en dos pasos ya está activada en tu cuenta.",
  not_found: "No encontramos lo que buscabas.",
  already_officer: "Ese alumno ya tiene un cargo.",
  position_taken: "Ese cargo ya est\u00e1 ocupado.",
  board_elected: "La comisión directiva salió de la última elección; no se puede cambiar a mano",
  invalid_position: "Eleg\u00ed un cargo v\u00e1lido.",
  invalid_range: "Revis\u00e1 el rango de fechas: puede tener hasta 31 d\u00edas.",
  invalid_quantity: "Ingres\u00e1 una cantidad v\u00e1lida.",
  invalid_day: "Eleg\u00ed un d\u00eda dentro del evento.",
  invalid_kind: "Eleg\u00ed un tipo de l\u00ednea v\u00e1lido.",
  budget_archived: "El presupuesto est\u00e1 archivado y no se puede editar.",
  budget_has_entries: "El presupuesto tiene movimientos ligados. Archivalo en lugar de borrarlo.",
  invalid_event_link: "Para elegir un rubro, seleccion\u00e1 primero un evento con presupuesto activo.",
  heading_not_in_budget: "Ese rubro no tiene l\u00edneas en el presupuesto del evento elegido.",
  invalid_amount: "Ingres\u00e1 un monto mayor a cero.",
  invalid_date: "Ingres\u00e1 una fecha v\u00e1lida.",
  future_date: "La fecha no puede ser futura.",
  term_required: "Escribí la gestión, por ejemplo «Gestión 2026».",
  description_required: "Escrib\u00ed una descripci\u00f3n para el precio de referencia.",
  description_too_long: "La descripci\u00f3n puede tener hasta 500 caracteres.",
  invalid_category: "Eleg\u00ed una categor\u00eda v\u00e1lida para el movimiento.",
  reserved_category: "Esa categor\u00eda est\u00e1 reservada para pagos de cuotas.",
  already_reversed: "Ese movimiento ya fue revertido. Actualizá la caja para ver la reversión.",
  cannot_reverse_reversal: "Una reversión no se puede revertir. Para corregirla, cargá un movimiento nuevo.",
  member_has_account: "Esa persona ya tiene una cuenta.",
  body_too_large: "El archivo es demasiado grande. El máximo es 1 MB.",
  file_too_large: "El archivo es demasiado grande. El máximo es 10 MB.",
  empty_file: "El archivo está vacío. Elegí otro comprobante.",
  unsupported_media_type: "El archivo tiene que ser CSV.",
  invalid_rows: "El archivo tiene filas con errores. No se cargó nada.",
  too_many_rows: "El archivo tiene más de 5000 filas. Dividilo en partes.",
  name_too_long: "El nombre puede tener hasta 120 caracteres.",
  phone_too_long: "El tel\u00e9fono puede tener hasta 30 caracteres.",
  zone_too_long: "La zona puede tener hasta 120 caracteres.",
  notes_too_long: "Las observaciones pueden tener hasta 2000 caracteres.",
  invalid_phone: "Revis\u00e1 el tel\u00e9fono: ingres\u00e1 entre 6 y 15 d\u00edgitos.",
  name_required: "Escribí un nombre.",
  category_exists: "Ya existe una categor\u00eda con ese nombre y sentido.",
  category_in_use: "La categor\u00eda tiene movimientos. Archivala en lugar de borrarla.",
  heading_exists: "Ya existe un rubro con ese nombre.",
  heading_in_use: "Ese rubro tiene contactos asociados. Archivalo en lugar de borrarlo.",
  reserved_heading: "El rubro «otros» es parte del sistema y no se puede editar, archivar ni borrar.",
  invalid_heading: "Elegí un rubro activo válido.",
  already_shared: "Este contacto ya está compartido o pendiente de aprobación.",
  already_pending: "Este contacto ya tiene una solicitud pendiente de aprobación.",
  not_shared: "Este contacto no está compartido en este momento.",
  election_frozen: "La elección ya abrió: no se puede cambiar el Centro de estudiantes.",
  empty_commission: "Elegí al menos un integrante para el Centro de estudiantes.",
  no_account: "Ese alumno todavía no tiene cuenta. Pedile que la active antes de sumarlo al Centro de estudiantes.",
  election_in_progress: "Ya hay una elección en curso en la escuela. Terminala antes de crear otra.",
  election_not_draft: "La elección ya no es un borrador: no se puede editar.",
  invalid_name: "Escribí un nombre para la elección de hasta 120 caracteres.",
  invalid_window: "Revisá las fechas de votación: el inicio tiene que ser futuro y el fin, posterior al inicio.",
  invalid_submission_period: "Revisá la presentación de listas: tiene que terminar antes de que empiece la votación.",
  invalid_positions: "Revisá los cargos: tiene que haber al menos uno, sin nombres vacíos ni repetidos.",
  mode_not_supported: "Por ahora solo se puede votar con voto secreto.",
  empty_roster: "El padrón está vacío. Cargá al menos un alumno antes de crear una cuota.",
  due_frozen: "Esta cuota ya tiene pagos o exenciones: solo podés cambiar el nombre.",
  already_exempt: "Este alumno ya está exento.",
  not_owed: "Este alumno no debe esta cuota.",
  overpayment: "El pago supera lo que falta pagar de la cuota.",
  exempt: "Este alumno está exento de esta cuota: no se le puede registrar un pago.",
  has_payments: "Este alumno ya tiene pagos de esta cuota: no se lo puede eximir.",
  election_annulled: "La elección fue anulada: ya no se puede cambiar.",
  election_published: "La votación ya terminó y el resultado está publicado: no se puede anular.",
  reason_required: "Escribí el motivo antes de anular la elección.",
  reason_too_long: "El motivo puede tener hasta 500 caracteres.",
  invalid_candidates: "Elegí un candidato distinto para cada cargo.",
  candidate_in_commission: "Quienes integran el Centro de estudiantes no pueden ser candidatos.",
  invalid_representative: "Elegí un alumno del padrón como apoderado.",
  submission_closed: "El período de presentación de listas no está abierto.",
  list_frozen: "Esta lista ya fue aprobada y no se puede cambiar.",
  list_rejected: "Esta lista ya fue rechazada.",
  list_name_taken: "Ya hay otra lista con ese nombre en esta elección.",
  candidate_on_other_list: "Uno de los alumnos elegidos ya es candidato en otra lista.",
  query_too_short: "Escribí al menos 3 letras para buscar.",
  election_not_open: "La votación no está abierta.",
  no_approved_lists: "La votación no se abrió porque no hay listas aprobadas.",
  not_in_electorate: "No estás en el padrón electoral de esta elección.",
  invalid_choice: "Elegí una lista aprobada o votá en blanco.",
  already_voted: "Ya votaste.",
  results_not_available: "Los resultados se ven cuando cierra la elección.",
  school_year_active_exists: "Ya hay un ciclo lectivo activo en la escuela. Cerralo antes de crear uno nuevo.",
  school_year_exists: "Ya existe un ciclo lectivo con ese nombre en la escuela.",
  school_year_closed: "Este ciclo lectivo ya está cerrado y no se puede modificar.",
  no_active_school_year: "No hay un ciclo lectivo activo en la escuela. Creá uno antes de cargar eventos.",
  event_already_has_budget: "Este evento ya tiene un presupuesto asociado.",
  event_cancelled: "Este evento está cancelado y no se puede editar.",
  event_not_draft: "Solo podés publicar eventos que estén en borrador.",
  event_not_published: "Solo podés cancelar eventos que estén publicados.",
  invalid_title: "Escribí un título para el evento de hasta 200 caracteres.",
  invalid_time: "Revisá el horario: usá formato HH:MM y asegurate de que el fin no sea anterior al inicio.",
  invalid_location: "El lugar puede tener hasta 200 caracteres.",
  invalid_description: "La descripción puede tener hasta 2000 caracteres.",
  invalid_sport: "Solo podés elegir un deporte en la categoría Deportiva. Elegí uno válido.",
  invalid_status: "Elegí un estado de evento válido.",
  invalid_cancellation_reason: "El motivo de cancelación puede tener hasta 500 caracteres.",
  course_exists: "Ya existe un curso con ese nombre en el ciclo lectivo.",
  course_archived: "Este curso está archivado y no puede recibir puntos.",
  course_already_archived: "Este curso ya está archivado.",
  course_not_archived: "Este curso ya está activo.",
  invalid_color: "Elegí un color válido para el curso (hasta 32 caracteres).",
  invalid_badge: "La etiqueta del curso puede tener hasta 32 caracteres.",
  stage_exists: "Ya existe una etapa con ese nombre en el ciclo lectivo.",
  invalid_stage_order: "Revisá el orden de etapas: incluí todas las etapas del ciclo sin repetir.",
  invalid_sort_order: "El orden de la etapa tiene que ser un número mayor o igual a cero.",
  discipline_exists: "Ya existe una disciplina con ese nombre en esa etapa.",
  invalid_points: "Ingresá una cantidad de puntos distinta de cero.",
  invalid_detail: "El detalle puede tener hasta 1000 caracteres.",
  invalid_ranking_link: "La etapa, disciplina o evento elegido no corresponde al ciclo lectivo.",
  schedule_disabled: "Activá el cronograma del evento antes de agregar o editar bloques.",
  day_out_of_event_range: "El día del bloque tiene que estar dentro de las fechas del evento.",
  invalid_shift: "Elegí un turno válido (Mañana o Tarde).",
  invalid_participant_mode: "Elegí si participan todos los cursos o una selección.",
  invalid_participants: "Elegí al menos un curso activo del mismo ciclo lectivo.",
  invalid_space: "El espacio puede tener hasta 200 caracteres.",
  invalid_schedule_status: "Elegí un estado de bloque válido.",
  invalid_points_at_stake: "Los puntos en juego tienen que ser mayores a cero.",
  invalid_status_note: "La nota de estado puede tener hasta 500 caracteres.",
  network: "No pudimos conectarnos. Revisá tu conexión e intentá de nuevo.",
};

/** Where the error happened, when the same code needs different advice. */
export type ErrorContext =
  | "entry"
  | "heading"
  | "category"
  | "budget"
  | "finance"
  | "due-exemption"
  | "access-code"
  | "change-password"
  | "election"
  | "election-list"
  | "event"
  | "mfa"
  | "mfa-recovery"
  | "ranking"
  | "reset"
  | "school-year"
  | "verify";

const jsonBodyError = { body_too_large: "El pedido es demasiado grande." };

const contextual: Record<ErrorContext, Record<string, string>> = {
  heading: {
    ...jsonBodyError,
    name_too_long: "Acortá el nombre del rubro a 60 caracteres como máximo.",
  },
  category: {
    ...jsonBodyError,
    name_too_long: "Acortá el nombre de la categoría a 60 caracteres como máximo.",
  },
  budget: {
    ...jsonBodyError,
    name_too_long: "Acortá el nombre del presupuesto a 120 caracteres como máximo.",
    description_too_long: "Acortá la descripción de la línea a 200 caracteres como máximo.",
  },
  entry: jsonBodyError,
  finance: {
    invalid_amount: "Ingres\u00e1 un monto positivo con hasta dos decimales.",
    invalid_date: "Eleg\u00ed una fecha v\u00e1lida.",
    description_required: "Escrib\u00ed una descripci\u00f3n.",
    unsupported_media_type: "El archivo tiene que ser JPG, PNG o PDF.",
    invalid_range: "Revisá las fechas: elegí las dos y que la de inicio no sea posterior a la de fin.",
  },
  "due-exemption": {
    reason_required: "Escribí el motivo de la exención.",
  },
  "access-code": {
    invalid_code: "El código no es válido, ya se usó o venció. Pedile uno nuevo a tu escuela.",
  },
  "change-password": {
    invalid_credentials: "La contraseña actual no es correcta.",
  },
  election: {
    election_frozen: "La votación ya empezó: la elección no se puede cambiar.",
  },
  "election-list": {
    invalid_name: "Escribí un nombre para la lista de hasta 80 caracteres.",
    reason_required: "Escribí el motivo del rechazo (hasta 500 caracteres).",
    election_frozen: "La votación ya empezó: las listas no se pueden cambiar.",
  },
  event: {
    invalid_category: "Elegí una categoría válida para el evento.",
    invalid_range: "Revisá las fechas: la fecha de fin no puede ser anterior a la de inicio.",
  },
  mfa: {
    invalid_code: "El código no es correcto o ya se usó. Probá con el próximo que muestre tu app.",
  },
  "mfa-recovery": {
    invalid_code: "El código de recuperación no es correcto o ya se usó. Revisá cómo lo escribiste o probá con otro de los que guardaste.",
  },
  reset: {
    invalid_token: "El enlace para restablecer no es válido o ya venció. Pedí uno nuevo.",
  },
  "school-year": {
    invalid_name: "Escribí un nombre para el ciclo lectivo de hasta 80 caracteres.",
  },
  // The API answers used, expired and unknown links alike, so one sentence covers them.
  verify: {
    invalid_token: "El enlace ya se usó o venció.",
  },
  ranking: {
    no_active_school_year: "Necesitás un ciclo lectivo activo para gestionar cursos, etapas o puntos.",
    school_year_closed: "El ciclo lectivo está cerrado y no acepta modificaciones en el ranking.",
    forbidden: "No tenés permiso para realizar esta acción sobre el ranking.",
    not_found: "No encontramos el curso, etapa, disciplina o movimiento indicado.",
    invalid_name: "El nombre no es válido o excede el largo permitido.",
    invalid_description: "La descripción no puede superar los 500 caracteres.",
    invalid_date: "Ingresá una fecha válida.",
    future_date: "La fecha del movimiento no puede ser futura.",
    reason_required: "Escribí un motivo.",
    reason_too_long: "El motivo no puede superar los 200 caracteres.",
    invalid_detail: "El detalle no puede superar los 1000 caracteres.",
    already_reversed: "Este movimiento de puntos ya fue revertido.",
  },
};

export function errorMessage(code: string, context?: ErrorContext): string {
  return (context && contextual[context][code]) ?? messages[code] ?? GENERIC;
}

/** Form fields an error code is about, so the form can mark them invalid and focus the first. */
const fieldsByCode: Record<string, string[]> = {
  recipient_required: ["recipient"],
  recipient_too_long: ["recipient"],
  subject_required: ["subject"],
  subject_too_long: ["subject"],
  invalid_amount: ["amount"],
  overpayment: ["amount"],
  invalid_date: ["date", "dueDate", "occurredOn"],
  future_date: ["date", "to", "occurredOn"],
  term_required: ["term"],
  invalid_range: ["from", "to"],
  description_required: ["description"],
  description_too_long: ["description"],
  invalid_credentials: ["email", "password", "currentPassword"],
  invalid_email: ["email"],
  email_in_use: ["email"],
  weak_password: ["password", "newPassword"],
  same_password: ["newPassword"],
  invalid_code: ["code", "recoveryCode"],
  name_required: ["name"],
  name_too_long: ["name"],
  category_exists: ["name"],
  heading_exists: ["name"],
  school_year_exists: ["name"],
  invalid_heading: ["headingId"],
  invalid_name: ["name"],
  invalid_window: ["startsAt", "endsAt"],
  invalid_submission_period: ["submissionStartsAt", "submissionEndsAt"],
  invalid_positions: ["position"],
  mode_not_supported: ["mode"],
  list_name_taken: ["name"],
  invalid_representative: ["representativeRosterMemberId"],
  reason_required: ["reason"],
  query_too_short: ["candidateQuery"],
  invalid_title: ["title"],
  invalid_time: ["startTime", "endTime"],
  invalid_location: ["location"],
  invalid_description: ["description"],
  invalid_cancellation_reason: ["cancellationReason"],
  invalid_color: ["color"],
  invalid_badge: ["badge"],
  invalid_points: ["points"],
  points_cannot_be_zero: ["points"],
  course_exists: ["name"],
  stage_exists: ["name"],
  discipline_exists: ["name"],
  course_archived: ["courses"],
  invalid_detail: ["detail"],
};

export function errorFields(code: string): string[] {
  return fieldsByCode[code] ?? [];
}
