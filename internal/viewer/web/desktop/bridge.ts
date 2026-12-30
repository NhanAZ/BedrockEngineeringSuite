export type Setup = { Library: string; Proxy: string; Archive: string; Version: string; Protocol: number };
export type Profile = { Name: string; State: string; Expiry: string; Default: boolean };
export type BedrockProfile = {
  ID: string;
  GameVersion: string;
  Channel: string;
  Support: string;
  RuntimeID: string;
  Protocol: number;
  Installed: boolean;
  Bundled: boolean;
};
export type BedrockRuntime = {
  ID: string;
  SourceRevision: string;
  Profiles: { ID: string; Active: boolean; Previous: boolean; Selectable: boolean }[];
};
export type BedrockProfileList = {
  Profiles: BedrockProfile[];
  Runtimes: BedrockRuntime[] | null;
  CanDownload: boolean;
  Warning: string;
};
export type BDSBuild = {
  id: string;
  build: { version: string; channel: string; platform: string };
  sha256: string;
};
export type BDSInstance = {
  instance: { name: string; build: BDSBuild["build"]; ipv4_port: number; ipv6_port: number };
  state: "stopped" | "running" | "locked" | "exited";
};
export type BDSView = { builds: BDSBuild[]; instances: BDSInstance[] };
export type BDSLog = { tail: string; truncated: boolean };
export type Session = {
  Path: string;
  Name: string;
  Started: string;
  Ended: string;
  Target: string;
  Status: string;
  Events: number;
  Bytes: number;
  Errors: number;
};
export type Status = {
  Events: number;
  Packets: number;
  Payload: number;
  ScanError: string;
  Command: string;
  Running: boolean;
  PacksOnly: boolean;
  Stopping: boolean;
  Interactive: boolean;
  Path: string;
  Log: string;
  Output: string;
  Failure: string;
  Started: number;
  Finished: number;
  Exit: number;
  Clipped: boolean;
};
export type Request = {
  Command: string;
  Args: string[];
  Output: string;
  ExternalVerifier?: boolean;
  BedrockVersion?: string;
};
export type WorldMapResponse = {
  world: {
    dimension: number;
    dimensions: number[];
    center: [number, number];
    min_chunk: [number, number];
    window_chunks: number;
    unknown_pixels: number;
    evicted_pixels: number;
    air_pixels: number;
    unresolved_palette_pixels: number;
    outside_sections: number;
    sections: number;
    applied: number;
    skipped_flows: number;
    issues: number;
    recent_issues: { sequence: number; reason: string }[] | null;
    section_evictions: number;
    blob_evictions: number;
    forgotten_areas: number;
    evicted_in_view: number;
    resident_sections: number;
    resident_layers: number;
    blob_bytes: number;
    section_limit: number;
    layer_limit: number;
    blob_byte_limit: number;
    blob_limit: number;
    marker_limit: number;
    image: string;
  };
  sequence: number;
  pending: boolean;
  status: string;
};
export type Picker = "dir" | "save" | "file";
type Bridge = {
  Setup(): Promise<Setup>;
  Accounts(): Promise<Profile[]>;
  BedrockProfiles(): Promise<BedrockProfileList>;
  InspectBedrockManifest(address: string): Promise<BedrockProfile[]>;
  InstallBedrockProfile(address: string, selection: string): Promise<void>;
  UpdateBedrockProfile(address: string, selection: string): Promise<void>;
  ActivateBedrockRuntime(profile: string, runtime: string): Promise<void>;
  RollbackBedrockProfile(profile: string): Promise<void>;
  RemoveBedrockRuntime(runtime: string): Promise<void>;
  BDSOpen(root: string): Promise<BDSView>;
  BDSList(): Promise<BDSView>;
  BDSCreate(build: string, name: string): Promise<BDSView>;
  BDSStart(name: string): Promise<BDSView>;
  BDSStop(name: string): Promise<BDSView>;
  BDSReadLog(name: string): Promise<BDSLog>;
  Sessions(root: string): Promise<{ Sessions: Session[]; Skipped: number }>;
  Pick(mode: Picker, name: string): Promise<string>;
  OpenCapture(path: string, live: boolean): Promise<void>;
  CloseCapture(): Promise<void>;
  WorldMap(path: string, dimension: number, centered: boolean, x: number, z: number): Promise<WorldMapResponse>;
  CloseWorldMap(): Promise<void>;
  Start(request: Request): Promise<void>;
  Status(): Promise<Status>;
  Send(line: string): Promise<void>;
  Stop(): Promise<void>;
};
declare global {
  interface Window {
    runtime: {
      WindowIsMaximised(): Promise<boolean>;
      WindowSetSize(width: number, height: number): void;
      WindowCenter(): void;
      WindowToggleMaximise(): void;
      WindowMinimise(): void;
      Quit(): void;
    };
    go: { main: { Desktop: Bridge } };
  }
}
export const bridge = window.go.main.Desktop;
export const basename = (p: string) => p.split(/[\\/]/).pop() || p;
export function size(bytes: number) {
  const n = bytes ? Math.min(4, Math.floor(Math.log(bytes) / Math.log(1024))) : 0;
  return (
    (bytes / 1024 ** n).toLocaleString(undefined, { maximumFractionDigits: 1 }) +
    " " +
    ["B", "KiB", "MiB", "GiB", "TiB"][n]
  );
}
export const clock = (seconds: number) =>
  [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
    .map((n) => String(n).padStart(2, "0"))
    .join(":");
