import type { Row } from "./types";
export function Payload({ row }: { row: Row }) {
  const extra = row.Extra;
  if (!extra || !("Payload" in extra)) return null;
  return (
    <pre className="payload">{JSON.stringify(extra.Payload, null, 2)}</pre>
  );
}
