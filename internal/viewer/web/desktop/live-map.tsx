import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { WorkspaceSelect } from "./controls";
import { bridge, basename, type Session, type WorldMapResponse } from "./bridge";

export function LiveMapPanel({ sessions, active }: { sessions: Session[]; active: string }) {
  const [path, setPath] = useState(active || sessions[0]?.Path || "");
  const [dimension, setDimension] = useState(0);
  const [center, setCenter] = useState<[number, number] | null>(null);
  const [result, setResult] = useState<WorldMapResponse>();
  const [error, setError] = useState("");

  useEffect(() => () => { void bridge.CloseWorldMap(); }, []);
  useEffect(() => {
    let stopped = false;
    let timer: number;
    setResult(undefined);
    setError("");
    if (!path) { void bridge.CloseWorldMap(); return; }
    const poll = async () => {
      let delay = 2000;
      try {
        const value = await bridge.WorldMap(path, dimension, center !== null, center?.[0] ?? 0, center?.[1] ?? 0);
        if (value.pending) delay = 100;
        if (!stopped) {
          setResult(value);
          setError("");
        }
      } catch (e) {
        if (!stopped) setError(String(e));
      }
      if (!stopped) timer = window.setTimeout(() => void poll(), delay);
    };
    void poll();
    return () => { stopped = true; window.clearTimeout(timer); };
  }, [path, dimension, center]);

  async function browse() {
    try {
      const selected = await bridge.Pick("dir", "");
      if (selected) { setPath(selected); setCenter(null); setDimension(0); }
    } catch (e) { setError(String(e)); }
  }
  function pan(dx: number, dz: number) {
    const origin = result?.world.center;
    if (!origin) return;
    const clamp = (v: number) => Math.max(-2147483648, Math.min(2147483647, v));
    setCenter([clamp(origin[0] + dx), clamp(origin[1] + dz)]);
  }
  const world = result?.world;
  return <>
    <section className="panel">
      <h2>Observed world</h2>
      <p>Read terrain from a capture. The map shows the highest observed primary-layer cells. Block identities require a verified palette.</p>
      <div className="field">
        <label htmlFor="map-capture">Capture</label>
        <WorkspaceSelect id="map-capture" value={path}
          onChange={(next) => { setPath(next); setCenter(null); setDimension(0); }}
          options={[
            { value: "", label: "Select a capture" },
            ...(path && !sessions.some((s) => s.Path === path) ? [{ value: path, label: basename(path) }] : []),
            ...sessions.map((s) => ({ value: s.Path, label: `${s.Name} · ${s.Status}` })),
          ]}
        />
      </div>
      <div className="actions">
        <Button variant="outline" onClick={() => void browse()}>Browse captures</Button>
      </div>
      <div className="field">
        <label htmlFor="map-dimension">Dimension ID</label>
        <Input id="map-dimension" type="number" min="-2147483648" max="2147483647" value={dimension}
          onChange={(e) => {
            const n = Number(e.target.value);
            if (e.target.value !== "" && Number.isInteger(n) && n >= -2147483648 && n <= 2147483647) {
              setDimension(n); setCenter(null);
            }
          }} />
      </div>
      {!!world?.dimensions.length && <p>Observed dimensions · {world.dimensions.join(", ")}</p>}
      {error && <p role="alert">{error}</p>}
      {world && result && <>
        <img src={world.image} alt="Top-down map of observed terrain" width={384} height={384}
          style={{ imageRendering: "pixelated", maxWidth: "100%", background: "#303030" }} />
        <p>Chunk window · {world.min_chunk.join(", ")} · {world.window_chunks} × {world.window_chunks}</p>
        <p>Gray · unknown. Brown · recently evicted. Blue · observed air. Other colors · unresolved network IDs.</p>
        <p>{world.unknown_pixels} unknown · {world.evicted_pixels} evicted · {world.air_pixels} air · {world.unresolved_palette_pixels} unresolved pixels</p>
        <p>{world.outside_sections} sections outside the view · {world.skipped_flows} other-flow events skipped · {world.issues} reconstruction issues</p>
        <p>{world.resident_sections}/{world.section_limit} sections · {world.resident_layers}/{world.layer_limit} layers · {world.blob_bytes.toLocaleString()}/{world.blob_byte_limit.toLocaleString()} cache bytes</p>
        {!!(world.section_evictions || world.blob_evictions) && <p role="status">
          Live cache evictions · {world.section_evictions} sections · {world.blob_evictions} blobs.
          {" "}{world.evicted_in_view} marked sections in this view · {world.forgotten_areas} older markers discarded.
          {" "}Original events remain in the capture.
        </p>}
        {!!world.recent_issues?.length && <details>
          <summary>Recent reconstruction issues</summary>
          <ul>{world.recent_issues.map((issue, index) => <li key={index}>Event {issue.sequence} · {issue.reason}</li>)}</ul>
        </details>}
        <p role="status">Capture {result.status} · event {result.sequence}{result.pending ? " · catching up" : ""}</p>
        <div className="actions">
          <Button variant="outline" onClick={() => pan(-world.window_chunks, 0)}>West</Button>
          <Button variant="outline" onClick={() => pan(world.window_chunks, 0)}>East</Button>
          <Button variant="outline" onClick={() => pan(0, -world.window_chunks)}>North</Button>
          <Button variant="outline" onClick={() => pan(0, world.window_chunks)}>South</Button>
          <Button variant="outline" onClick={() => setCenter(null)}>Follow latest</Button>
        </div>
      </>}
    </section>
  </>;
}
