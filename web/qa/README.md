# Note register at 360 px (#170, CS-11)

Use an authorized local QA Officer session with MFA, an existing synthetic note
and the **Nueva nota** form visible at `http://localhost:<port>/notas`.
Choose **Sistema** and start without device or media emulation.
The check does not submit the form, download files or inspect note contents.

In an ego-browser Node.js round, use the authorized page handle and the absolute
file URL of this checkout (on Windows, `file:///C:/.../web/qa/note-register.mjs`):

```js
const { checkRegister } = await import("file:///absolute/path/to/web/qa/note-register.mjs");
console.log(await checkRegister(page));
```

Expect light and dark samples, each with a 360 px viewport and a populated
register. Each pair is `[clientWidth, scrollWidth]`. Overflow, missing content,
a wrong viewport or an unchanged background fails the check. Emulation is
cleared even on failure. This is a browser check, not part of Vitest.
