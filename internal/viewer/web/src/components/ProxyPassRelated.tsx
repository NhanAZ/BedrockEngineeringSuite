import * as React from "react";
import { Button } from "@/components/ui/button";
import { fetchProxyPassRelated } from "@/lib/api";
import type { ProxyPassRelatedResponse } from "@/types/capture";

const pageSize = 50;

export function ProxyPassRelated({ sequence, correlation, onSelect }: {
  sequence: number;
  correlation: string;
  onSelect: (sequence: number) => void;
}) {
  const [offset, setOffset] = React.useState(0);
  const [result, setResult] = React.useState<ProxyPassRelatedResponse | null>(null);
  const [error, setError] = React.useState<string | null>(null);
  React.useEffect(() => {
    if (correlation === "0") return;
    const controller = new AbortController();
    setResult(null);
    setError(null);
    fetchProxyPassRelated(sequence, offset, controller.signal)
      .then(setResult)
      .catch((reason: unknown) => {
        if (!controller.signal.aborted) setError(reason instanceof Error ? reason.message : String(reason));
      });
    return () => controller.abort();
  }, [sequence, offset, correlation]);

  return (
    <section className="space-y-2 rounded-md border bg-card/60 p-3" aria-label="ProxyPass correlation">
      <h3 className="text-sm font-medium">ProxyPass correlation <span className="font-mono">#{correlation}</span></h3>
      {correlation === "0" ? (
        <p className="text-xs text-muted-foreground">The source recorded no reception correlation.</p>
      ) : (
        <>
          <p className="text-xs text-muted-foreground">Other records with this source ID, in original event order and the same session and direction.</p>
          {error && <p role="alert" className="text-xs text-destructive">{error}</p>}
          {!result && !error && <p className="text-xs text-muted-foreground">Loading related records…</p>}
          {result && <>
            {result.total === 0 && <p className="text-xs text-muted-foreground">No other matching records.</p>}
            <div className="flex flex-wrap gap-1.5">
              {result.rows.map(row => (
                <Button key={row.sequence} variant="outline" size="sm" onClick={() => onSelect(row.sequence)}>
                  #{row.sequence} {row.stage} {row.packet?.name || row.kind}
                </Button>
              ))}
            </div>
            {result.total > pageSize && <div className="flex items-center gap-2">
              <Button variant="outline" size="sm" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - pageSize))}>Previous</Button>
              <span className="text-xs text-muted-foreground">{offset + 1}–{Math.min(offset + pageSize, result.total)} of {result.total}</span>
              <Button variant="outline" size="sm" disabled={offset + pageSize >= result.total} onClick={() => setOffset(offset + pageSize)}>Next</Button>
            </div>}
          </>}
        </>
      )}
    </section>
  );
}
