import { useEffect, useState } from "react";
import { FolderOpen, RefreshCw, Play, Square, Terminal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { WorkspaceSelect } from "./controls";
import { bridge, type BDSLog, type BDSView } from "./bridge";

export function BDSPanel({ fail }: { fail: (error: unknown) => void }) {
  const [root, setRoot] = useState(() => localStorage.getItem("workspace.bds-root") || "");
  const [opened, setOpened] = useState("");
  const [view, setView] = useState<BDSView>({ builds: [], instances: [] });
  const [build, setBuild] = useState("");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [log, setLog] = useState<{ name: string; data: BDSLog }>();

  async function open(path: string) {
    if (!path.trim()) return;
    setBusy(true);
    try {
      const next = await bridge.BDSOpen(path);
      setView(next);
      setOpened(path);
      setRoot(path);
      setBuild("");
      setLog(undefined);
      localStorage.setItem("workspace.bds-root", path);
    } catch (e) { fail(e); } finally { setBusy(false); }
  }
  useEffect(() => {
    if (root) void open(root);
    // Restore the selected root when returning to this page.
  }, []);

  async function update(action: () => Promise<BDSView>) {
    setBusy(true);
    try { setView(await action()); } catch (e) { fail(e); } finally { setBusy(false); }
  }
  async function browse() {
    try {
      const path = await bridge.Pick("dir", "");
      if (path) await open(path);
    } catch (e) { fail(e); }
  }
  async function readLog(instance: string) {
    setBusy(true);
    try { setLog({ name: instance, data: await bridge.BDSReadLog(instance) }); }
    catch (e) { fail(e); } finally { setBusy(false); }
  }
  const selected = view.builds.some((b) => b.id === build) ? build : view.builds[0]?.id || "";
  return (
    <>
      <section className="panel">
        <h2>BDS management root</h2>
        <p>Choose a trusted local folder containing installed builds. Starting an instance runs its server executable.</p>
        <div className="field">
          <label htmlFor="bds-root">Management root</label>
          <Input id="bds-root" value={root} disabled={busy} onChange={(e) => setRoot(e.target.value)} />
        </div>
        <div className="actions">
          <Button variant="outline" disabled={busy} onClick={() => void browse()}><FolderOpen /> Browse</Button>
          <Button disabled={busy || !root.trim()} onClick={() => void open(root)}>Open root</Button>
          <Button variant="outline" disabled={busy || !opened} onClick={() => void update(() => bridge.BDSList())}>
            <RefreshCw /> Refresh
          </Button>
        </div>
        {opened && <p className="path">Active root · {opened}</p>}
      </section>
      {opened && (
        <>
          <section className="panel">
            <h2>Create an isolated instance</h2>
            <div className="fieldgrid">
              <div className="field">
                <label htmlFor="bds-build">Installed build</label>
                <WorkspaceSelect id="bds-build" value={selected} disabled={busy || !selected} onChange={setBuild}
                  options={selected ? view.builds.map(({ id, build }) => ({
                    value: id, label: `${build.version} · ${build.channel} · ${build.platform}`,
                  })) : [{ value: "", label: "No installed builds" }]}
                />
              </div>
              <div className="field">
                <label htmlFor="bds-name">Instance name</label>
                <Input id="bds-name" value={name} disabled={busy} onChange={(e) => setName(e.target.value)} />
              </div>
            </div>
            <Button disabled={busy || !selected || !name.trim()} onClick={() => void update(async () => {
              const next = await bridge.BDSCreate(selected, name.trim());
              setName("");
              return next;
            })}>Create instance</Button>
          </section>
          <h2>Instances</h2>
          {!view.instances.length && <p>No managed instances.</p>}
          {view.instances.map(({ instance, state }) => (
            <div className="rowcard bds-instance" key={instance.name}>
              <div>
                <b>{instance.name}</b> <span className="status">{state}</span>
                <p>{instance.build.version} · port {instance.ipv4_port}</p>
              </div>
              <span className="spacer" />
              <Button variant="outline" disabled={busy || state !== "stopped"} onClick={() => void update(() => bridge.BDSStart(instance.name))}>
                <Play /> Start
              </Button>
              <Button variant="outline" disabled={busy || !["running", "exited"].includes(state)} onClick={() => void update(() => bridge.BDSStop(instance.name))}>
                <Square /> Stop
              </Button>
              <Button variant="outline" disabled={busy} onClick={() => void readLog(instance.name)}>
                <Terminal /> View log
              </Button>
            </div>
          ))}
          {log && (
            <section className="panel">
              <h2>Log · {log.name}</h2>
              {log.data.truncated && <p>Showing the last 64 KiB.</p>}
              <pre>{log.data.tail}</pre>
            </section>
          )}
        </>
      )}
    </>
  );
}
