// Local, read-only simulation. From web/: node scripts/impeccable-preview.mjs [port] [officer|school_admin|guest]
// For /ingresar, start a separate instance: node scripts/impeccable-preview.mjs 5200 guest
import { readFile } from "node:fs/promises";
import { createServer } from "node:http";
import { resolve } from "node:path";
import { build } from "vite";

const host = "127.0.0.1";
const port = Number(process.argv[2] ?? 5198);
const role = process.argv[3] ?? "officer";
if (!Number.isInteger(port) || port < 1 || port > 65535 || !["officer", "school_admin", "guest"].includes(role)) {
  throw new Error("Uso: node scripts/impeccable-preview.mjs [puerto] [officer|school_admin|guest]");
}

const schoolName = "Escuela del Parque · Simulación";
const me = {
  userId: "demo", email: "centro@example.invalid", emailVerified: true,
  tenantId: "parque", tenantName: schoolName, role, mfa: "satisfied",
};
const today = Date.now() - 3 * 3600000; // Argentina (UTC−03)
const day = (offset) => new Date(today + offset * 86400000).toISOString().slice(0, 10);
const createdAt = day(-12) + "T12:00:00Z";
const schoolYearId = day(0).slice(0, 4);
const publicYear = { id: schoolYearId, name: schoolYearId, status: "active", closedAt: null, championCourseIds: [] };
const management = { schoolYearId, canManage: role === "officer" };

const publicEvents = [
  ["books", -4, "Colecta de libros", "solidaria", "Biblioteca", "Recibimos libros para la biblioteca escolar."],
  ["fair", 3, "Feria del libro", "cultural", "Patio central", "Traé un libro para intercambiar con otros cursos."],
  ["reading", 9, "Ronda de lectura", "cultural", "Biblioteca", "Elegí un cuento para leer en grupo."],
].map(([id, offset, title, category, location, description]) => ({
  id, schoolYearId, title, category, location, description, startsOn: day(offset), endsOn: day(offset),
  startTime: "10:00", endTime: "12:00", status: "published", cancellationReason: null,
  awardsPoints: id === "books", stageId: id === "books" ? "collection" : null, hasSchedule: false,
}));

// Keep the entire build in memory. No dev server, proxy, filesystem routes or project config.
const root = resolve(import.meta.dirname, "..");
const { output } = await build({
  root,
  define: { __PATIO_PREVIEW__: JSON.stringify(publicEvents.find(event => event.id === "fair")) },
  configFile: false,
  envDir: false,
  logLevel: "error",
  css: { postcss: { plugins: [] } },
  build: { write: false, copyPublicDir: false, assetsInlineLimit: 0 },
});
const assets = new Map(output.map((file) => ["/" + file.fileName, file.type === "chunk" ? file.code : file.source]));
assets.set("/theme.js", await readFile(resolve(root, "public/theme.js")));
const html = assets.get("/index.html").toString();
const types = { html: "text/html", js: "text/javascript", css: "text/css", woff2: "font/woff2" };

const events = publicEvents.map(({ hasSchedule, ...event }) => ({
  ...event, scheduleEnabled: hasSchedule, hasBudget: false, budgetId: null, createdAt, updatedAt: createdAt,
}));
const stage = { id: "collection", name: "Colecta de libros", sortOrder: 0, eventId: "books", disciplines: [] };
const stages = [{ ...stage, schoolYearId, createdAt }];
const standings = [
  ["5° A", "#086354", 48], ["4° B", "#5844b2", 36], ["6° A", "#bd482d", 31], ["3° B", "#205b99", 24],
].map(([name, color, totalPoints], index) => ({
  rank: index + 1, totalPoints, isChampion: false,
  course: { id: `course-${index}`, name, color, badge: null, archived: false },
}));
const courses = standings.map(({ course: { id, name, color, badge } }) => ({
  id, name, color, badge, schoolYearId, archivedAt: null, createdAt,
}));
const publicEntries = standings.map(({ course, totalPoints }) => ({
  id: `points-${course.id}`, points: totalPoints, occurredOn: day(-4), reason: "Libros para la biblioteca",
  detail: "Un punto por libro donado", reversesEntryId: null, reversedByEntryId: null, createdAt: day(-4) + "T16:00:00Z",
}));
const entries = publicEntries.map((entry, index) => ({
  ...entry, schoolYearId, stageId: stage.id, stageName: stage.name, disciplineId: null, disciplineName: null,
  courseId: courses[index].id, courseName: courses[index].name, recordedBy: me.userId, recordedByName: "Comisión de prueba",
}));

const roster = ["Estudiante Alfa", "Estudiante Beta", "Estudiante Gamma"].map((fullName, index) => ({
  id: `demo-${index}`, fullName, documentNumber: `0000000${index + 1}`, hasActiveCode: index === 1, hasAccount: index === 0,
}));
const due = {
  id: "library", name: "Fondo para la biblioteca", amountCents: 200000, dueDate: day(10), createdAt,
  owingCount: roster.length, totalCount: roster.length,
};
const categories = [
  { id: "sales", name: "Ventas", direction: "income", active: true, reserved: false },
  { id: "dues", name: "Cuotas", direction: "income", active: true, reserved: true },
  { id: "materials", name: "Materiales", direction: "expense", active: true, reserved: false },
];
const transactions = [
  [categories[2], -2, 3500000, "Compra de libros para la biblioteca"],
  [categories[0], -7, 8000000, "Venta de bonos para la feria"],
].map(([category, offset, amountCents, description]) => ({
  id: `entry-${category.id}`, categoryId: category.id, direction: category.direction, amountCents, description,
  date: day(offset), recordedBy: "Comisión de prueba", recordedAt: day(offset) + "T15:00:00Z", hasReceipt: false,
}));
const balanceCents = transactions.reduce((sum, t) => sum + (t.direction === "income" ? t.amountCents : -t.amountCents), 0);
const templates = [["solicitud", "Solicitud"], ["invitacion", "Invitación"], ["informe", "Informe"]]
  .map(([id, name]) => ({ id, name, own: false, systemFields: ["destinatario", "asunto"], freeFields: [] }));

const portal = "/api/public/schools/parque";
const replies = new Map([
  [portal, { slug: "parque", schoolName, publicAccountabilityEnabled: false, schoolYears: [publicYear] }],
  [portal + "/events", { schoolYearId, events: publicEvents }],
  [portal + "/ranking", { schoolYearId, standings, stages: [stage] }],
  ["/api/auth/me", me],
  ["/api/electoral-commission", { commission: null, isMember: false, canDesignate: false }],
  ["/api/school-years", { schoolYears: [{ ...publicYear, createdAt }], canManage: true }],
  ["/api/events", { ...management, events }],
  ["/api/courses", { schoolYearId, courses, canManage: true }],
  ["/api/ranking/leaderboard", {
    ...management, stages, canManageCourses: true,
    standings: standings.map((row, index) => ({ ...row, course: courses[index] })),
  }],
  ["/api/ranking/stages", { ...management, stages }],
  ["/api/ranking/point-entries", { ...management, entries }],
  ["/api/event-budgets", []],
  ["/api/finance/categories", categories],
  ["/api/finance/balance", { balanceCents }],
  ["/api/finance/entries", transactions],
  ["/api/finance/dues/mine", []],
  ["/api/finance/dues", [due]],
  ["/api/finance/dues/library", {
    ...due, members: roster.map(({ id, fullName }) => ({ rosterMemberId: id, fullName, status: "owing", paidCents: 0 })),
  }],
  ["/api/notes/templates", { templates }],
  ["/api/notes/student-center-name", { name: "Centro de Estudiantes del Parque" }],
  ["/api/notes", { notes: [{
    id: "fair", number: 12, year: Number(day(-1).slice(0, 4)), issuedOn: day(-1), issuedBy: me.userId,
    templateId: "invitacion", recipient: "Dirección", subject: "Invitación a la feria del libro",
  }] }],
]);
if (role === "school_admin") replies.set("/api/roster", roster);
standings.forEach((row, index) => {
  replies.set(`${portal}/ranking/courses/${row.course.id}`, {
    ...row, schoolYearId,
    stages: [{ stage, subtotalPoints: row.totalPoints, stageEntries: [publicEntries[index]], disciplines: [] }],
  });
});

createServer((req, res) => {
  res.setHeader("Cache-Control", "no-store");
  res.setHeader("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; form-action 'none'; frame-ancestors 'none'");
  function json(status, body) {
    res.writeHead(status, { "Content-Type": "application/json; charset=utf-8" });
    res.end(JSON.stringify(body));
  }
  if (req.headers.host !== `${host}:${port}`) return json(403, { error: "forbidden" });
  if (req.method !== "GET") {
    res.setHeader("Allow", "GET");
    return json(405, { error: "preview_read_only" });
  }
  const path = req.url.split("?")[0];
  if (role === "guest" && path.startsWith("/api/") && path !== portal && !path.startsWith(portal + "/")) {
    return json(401, { error: "unauthenticated" });
  }
  if (replies.has(path)) return json(200, replies.get(path));
  if (path === "/api" || path.startsWith("/api/")) return json(404, { error: "not_found" });
  if (path !== "/index.html" && assets.has(path)) {
    res.setHeader("Content-Type", types[path.split(".").at(-1)] ?? "application/octet-stream");
    return res.end(assets.get(path));
  }
  res.setHeader("Content-Type", "text/html; charset=utf-8");
  res.end(role === "guest" || path === "/ingresar"
    ? html.replace("<body>", "<body><aside>Simulación local · No ingreses datos reales.</aside>")
    : html);
}).listen(port, host, () => console.log(`Simulación local de solo lectura (${role}): http://${host}:${port}/`));
