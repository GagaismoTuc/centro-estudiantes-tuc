import { reportFailure } from "./call.ts";

export type DownloadResult = { ok: true; blob: Blob; headers: Headers } | { ok: false; code: string };

export async function downloadFile(path: string): Promise<DownloadResult> {
  try {
    const response = await fetch(new Request(new URL(`/api${path}`, window.location.origin)));
    if (!response.ok) {
      const body = await response.json().catch(() => ({})) as { error?: string };
      const code = body.error ?? "server_error";
      reportFailure(code);
      return { ok: false, code };
    }
    return { ok: true, blob: await response.blob(), headers: response.headers };
  } catch {
    return { ok: false, code: "network" };
  }
}
