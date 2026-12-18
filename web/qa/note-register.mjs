export async function checkRegister(page) {
  const url = new URL(await page.url());
  if (url.hostname !== "localhost" || url.pathname !== "/notas") {
    throw new Error("Open the local QA Notes page first");
  }
  const results = [];
  try {
    await page.cdp("Emulation.setDeviceMetricsOverride", {
      width: 360, height: 800, deviceScaleFactor: 1, mobile: true,
    });
    for (const theme of ["light", "dark"]) {
      await page.cdp("Emulation.setEmulatedMedia", {
        features: [{ name: "prefers-color-scheme", value: theme }],
      });
      const sample = await page.evaluate(async () => {
        await document.fonts.ready;
        await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
        const widths = element => element && [element.clientWidth, element.scrollWidth];
        return {
          viewport: innerWidth,
          background: getComputedStyle(document.body).backgroundColor,
          rows: document.querySelectorAll(".note-register > li button").length,
          widths: {
            html: widths(document.documentElement),
            body: widths(document.body),
            register: widths(document.querySelector(".note-register")),
            form: widths(document.querySelector("main form:has(#note-template)")),
          },
        };
      });
      if (sample.viewport !== 360 || sample.widths.html[0] !== 360) {
        throw new Error("Expected a 360 CSS pixel viewport");
      }
      if (!sample.rows || !sample.widths.register?.[0] || !sample.widths.form?.[0]) {
        throw new Error("Missing populated register or issue form");
      }
      for (const [name, [client, scroll]] of Object.entries(sample.widths)) {
        if (scroll > client) throw new Error(`${theme}: ${name} overflows`);
      }
      results.push({ theme, ...sample });
    }
    if (results[0].background === results[1].background) throw new Error("Theme did not change");
    return results;
  } finally {
    try {
      await page.cdp("Emulation.setEmulatedMedia", { features: [] });
    } finally {
      await page.cdp("Emulation.clearDeviceMetricsOverride");
    }
  }
}
