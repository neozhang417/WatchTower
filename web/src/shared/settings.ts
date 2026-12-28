export const settings = {
  refreshMs: 5000,
  alertMs: 15000,
  muteMs: 1800000,
  incidentLimit: 100000,
};
export async function loadSettings() {
  try {
    const response = await fetch("/api/settings", {
      signal: AbortSignal.timeout(3000),
    });
    if (!response.ok) return;
    const values = await response.json();
    for (const key of Object.keys(settings) as (keyof typeof settings)[]) {
      const n = values[key];
      if (Number.isSafeInteger(n) && n >= (key === "incidentLimit" ? 1 : 1000))
        settings[key] = n;
    }
  } catch {
    /* Keep defaults when serving the UI with an older backend. */
  }
}
