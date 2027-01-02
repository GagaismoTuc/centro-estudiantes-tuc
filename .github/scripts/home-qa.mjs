import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { createRequire } from "node:module";
import { join } from "node:path";

const origin = "http://127.0.0.1:5198";
const events = {
  books: {
    id: "fair", title: "Feria del libro", category: "cultural", sport: null, hasSchedule: false,
    startsOn: "2030-05-14", endsOn: "2030-05-14", startTime: "10:15", endTime: "12:30", location: "Biblioteca azul",
  },
  football: {
    id: "cup", title: "Torneo de fútbol", category: "deportiva", sport: "football", hasSchedule: true,
    startsOn: "2030-06-23", endsOn: "2030-06-23", startTime: "14:45", endTime: "17:30", location: "Cancha verde",
  },
  school: undefined,
};
const viewports = { mobile: { width: 360, height: 800 }, desktop: { width: 1366, height: 768 } };
let stage = "runner setup";
let sample = "preview";

function readable(feature) {
  if (document.documentElement.scrollWidth > document.documentElement.clientWidth) return false;
  const walker = document.createTreeWalker(feature, NodeFilter.SHOW_TEXT);
  const range = document.createRange();
  while (walker.nextNode()) {
    const node = walker.currentNode;
    if (!node.textContent.trim() || node.parentElement.closest("svg, .visually-hidden")) continue;
    range.selectNodeContents(node);
    const rects = Array.from(range.getClientRects()).filter(rect => rect.width && rect.height);
    if (!rects.length) return false;
    for (let el = node.parentElement; el; el = el.parentElement) {
      const style = getComputedStyle(el);
      if (style.visibility !== "visible" || Number(style.opacity) === 0) return false;
      const box = el.getBoundingClientRect();
      for (const rect of rects) {
        if (rect.left < -1 || rect.right > innerWidth + 1) return false;
        if (style.overflowX !== "visible" && (rect.left < box.left - 1 || rect.right > box.right + 1)) return false;
        if (style.overflowY !== "visible" && (rect.top < box.top - 1 || rect.bottom > box.bottom + 1)) return false;
      }
    }
  }
  return true;
}

async function checkCopy(feature, scene, event) {
  const heading = feature.getByRole("heading", { level: 1, name: event?.title ?? "¡Hola!", exact: true });
  const name = !event ? "Calendario" : event.hasSchedule ? "Ver fixture" : "Ver calendario";
  const link = feature.getByRole("link", { name, exact: true });
  stage = "heading and action";
  await heading.waitFor();
  await link.waitFor();
  assert.equal(await link.getAttribute("href"), event?.hasSchedule ? `/eventos/${event.id}/cronograma` : "/calendario");
  stage = "calendar details";
  const copy = await feature.innerText();
  for (const other of Object.values(events)) {
    if (!other || other === event) continue;
    for (const stale of [other.title, other.location, other.startTime, other.endTime]) assert(!copy.includes(stale));
  }
  if (event) {
    const date = feature.locator(`time[datetime="${event.startsOn}"]`);
    assert.match(await date.innerText(), scene === "books" ? /14.*mayo/i : /23.*junio/i);
    for (const detail of [event.startTime, event.endTime, event.location]) assert(copy.includes(detail));
  } else {
    const main = feature.page().getByRole("main");
    assert.equal(await main.locator('a[href="/calendario"]').count(), 1);
    assert.equal(await main.getByRole("link", { name: "Ver calendario", exact: true }).count(), 0);
    assert.equal(await feature.locator("time").count(), 0);
    assert.doesNotMatch(copy, /\d{1,2}:\d{2}|Ver fixture/);
  }
  stage = "overflow and clipping";
  assert(await feature.evaluate(readable));
  return link;
}

async function checkPage(page, scene, theme, output) {
  const event = events[scene];
  await page.addInitScript(value => localStorage.setItem("color-scheme", value), theme);
  await page.routeWebSocket(/.*/, socket => socket.close());
  await page.route("**/*", route => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.origin !== origin || request.method() !== "GET") return route.abort();
    if (url.pathname === "/api/featured-event") return route.fulfill({ json: { privateCalendar: true, event } });
    return route.continue();
  });
  stage = "GET /api/featured-event";
  await Promise.all([page.waitForResponse(`${origin}/api/featured-event`), page.goto(origin)]);
  stage = "decorative scene";
  const feature = page.locator(".patio__feature");
  const art = feature.locator("svg[data-scene]");
  await feature.locator(`svg[data-scene="${scene}"]`).waitFor();
  assert.equal(await art.getAttribute("data-scene"), scene);
  assert(await art.evaluate(svg => Boolean(svg.closest('[aria-hidden="true"]'))));
  stage = "theme";
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  assert.equal(await page.evaluate(() => getComputedStyle(document.documentElement).colorScheme), theme);
  const link = await checkCopy(feature, scene, event);
  stage = "Tab focus";
  for (let i = 0; i < 50; i++) {
    await page.keyboard.press("Tab");
    if (await link.evaluate(el => el === document.activeElement)) break;
  }
  assert(await link.evaluate(el => {
    const style = getComputedStyle(el);
    return el.matches(":focus-visible") && parseFloat(style.outlineWidth) > 0 && style.outlineColor !== "rgba(0, 0, 0, 0)";
  }));
  stage = "synthetic screenshot";
  await page.screenshot({ path: join(output, `${sample}.png`), fullPage: true, animations: "disabled" });
  await art.evaluate(svg => svg.style.setProperty("display", "none", "important"));
  await checkCopy(feature, scene, event);
}

async function run() {
  assert.equal(process.env.GITHUB_ACTIONS, "true");
  assert.equal(process.env.GITHUB_REF, "refs/heads/qa/featured-event-216-browser");
  const output = join(process.env.RUNNER_TEMP, "home-qa");
  const { chromium } = createRequire(join(output, "runner.mjs"))("playwright-core");
  stage = "preview startup";
  const preview = spawn(process.execPath, ["scripts/impeccable-preview.mjs", "5198", "officer"], {
    cwd: "web", stdio: ["ignore", "pipe", "ignore"],
  });
  const closed = once(preview, "close");
  let browser;
  try {
    const [message] = await Promise.race([
      once(preview.stdout, "data", { signal: AbortSignal.timeout(60000) }),
      closed,
    ]);
    assert(Buffer.isBuffer(message) && message.toString().includes(origin));
    stage = "Chrome launch";
    browser = await chromium.launch({ channel: "chrome" });
    for (const scene of Object.keys(events)) {
      for (const [size, viewport] of Object.entries(viewports)) {
        for (const theme of ["light", "dark"]) {
          sample = `${scene}-${size}-${theme}`;
          stage = "isolated page";
          const page = await browser.newPage({ viewport, serviceWorkers: "block", colorScheme: theme === "dark" ? "light" : "dark" });
          page.setDefaultTimeout(8000);
          await checkPage(page, scene, theme, output);
          await page.close();
          console.log(`PASS ${sample}`);
        }
      }
    }
  } finally {
    preview.kill("SIGTERM");
    const force = setTimeout(() => preview.kill("SIGKILL"), 3000);
    await closed;
    clearTimeout(force);
    await browser?.close();
  }
}

try {
  await run();
} catch {
  console.error(`FAIL ${sample}: ${stage}`);
  process.exitCode = 1;
}
