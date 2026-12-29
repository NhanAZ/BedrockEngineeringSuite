import { spawn, type ChildProcessWithoutNullStreams } from 'node:child_process';

export const CAPTURE_SCHEMA = 'bedrockdebugproxy.capture.v1';
export const NETWORK_SCHEMA = 'bedrockdebugproxy.golem.network.v1';
export const MCP_CONTRACT = 'bedrock-engineering-suite.mcp.v1';
const MAX_OUTPUT = 32 * 1024 * 1024;
const MAX_DIAGNOSTIC = 64 * 1024;
const MAX_LINE = 2 * 1024 * 1024;

export interface BedrockProfile {
  profile_id: string; game_version: string; protocol: number;
  runtime_id?: string; decoder_revision?: string;
}
export interface Verification {
  capture_id: string; status: string; events: number; blobs: number; issues: string[] | null;
}
export interface Analysis {
  schema: string; capture_id: string; status: string; complete: boolean;
  observed_events: number; limitations?: string[]; verification_issues?: string[];
  [key: string]: unknown;
}
export interface CaptureEvent {
  schema: string; sequence: number; time: string; kind: string;
  direction?: string; packet?: { id: number; name?: string; [key: string]: unknown };
  [key: string]: unknown;
}
export interface CapturePageOptions { from?: number; through?: number; limit?: number; signal?: AbortSignal }
export interface NetworkOptions {
  server: string; profileId: string; auth: 'device' | 'none'; capture?: string; followTransfers?: boolean;
}
export type NetworkOperation = 'wait_form' | 'current_form' | 'select_form' | 'submit_form' |
  'use_item' | 'chat' | 'wait' | 'stability' | 'observe' | 'report' | 'quit';
export interface NetworkRequest {
  op: NetworkOperation; id?: string; message?: string; index?: number; slot?: number;
  response?: unknown; duration?: string;
}
export interface NetworkResponse {
  schema: string; id?: string; ok: boolean; result?: unknown; error?: string;
}

/** Diagnostics and partial results can contain private data. */
export class SuiteError extends Error {
  readonly exitCode: number; readonly diagnostics: string; readonly partial: unknown;
  constructor(message: string, exitCode = -1, diagnostics = '', partial?: unknown, cause?: unknown) {
    super(message, { cause }); this.name = 'SuiteError';
    this.exitCode = exitCode; this.diagnostics = diagnostics; this.partial = partial;
  }
}

function object(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
function json(data: string): unknown {
  try { return JSON.parse(data); } catch (cause) { throw new SuiteError('Invalid suite JSON', -1, '', undefined, cause); }
}
function lines(data: string): unknown[] {
  return data.split(/\r?\n/).filter(x => x.trim()).map(json);
}
function sequence(value: number | undefined, name: string): number {
  if (value !== undefined && (!Number.isSafeInteger(value) || value < 0)) throw new RangeError(`Invalid ${name}`);
  return value ?? 0;
}
function profile(id: string): void {
  if (!id.trim() || id.trim() !== id) throw new TypeError('An exact Bedrock profile ID is required');
}

/** Runs a trusted suite executable without a shell. Authentication remains with the suite. */
export class SuiteClient {
  readonly executable: string;
  constructor(executable: string) {
    if (!executable.trim()) throw new TypeError('A trusted suite executable is required');
    this.executable = executable;
  }
  private run(args: string[], input = '', signal?: AbortSignal): Promise<string> {
    signal?.throwIfAborted();
    return new Promise((resolve, reject) => {
      const child = spawn(this.executable, args, { windowsHide: true, stdio: 'pipe' });
      const out: Buffer[] = [], err: Buffer[] = [];
      let size = 0, diagnosticSize = 0, overflow = false;
      const abort = () => { child.kill(); };
      signal?.addEventListener('abort', abort, { once: true });
      child.stdout.on('data', (chunk: Buffer) => {
        size += chunk.length;
        if (size > MAX_OUTPUT) { overflow = true; child.kill(); } else out.push(chunk);
      });
      child.stderr.on('data', (chunk: Buffer) => {
        if (diagnosticSize < MAX_DIAGNOSTIC) err.push(chunk.subarray(0, MAX_DIAGNOSTIC - diagnosticSize));
        diagnosticSize += chunk.length;
      });
      child.on('error', cause => { signal?.removeEventListener('abort', abort); reject(new SuiteError('Unable to start suite', -1, '', undefined, cause)); });
      child.stdin.on('error', () => {});
      child.stdin.end(input);
      child.on('close', (code) => {
        signal?.removeEventListener('abort', abort);
        if (signal?.aborted) { reject(signal.reason); return; }
        const stdout = Buffer.concat(out).toString('utf8');
        const diagnostic = Buffer.concat(err).toString('utf8');
        if (code !== 0 || overflow) {
          let partial: unknown;
          try { partial = args.includes('network') ? lines(stdout) : stdout ? json(stdout) : undefined; } catch { partial = undefined; }
          reject(new SuiteError(overflow ? 'Suite output limit exceeded' : 'Suite command failed', code ?? -1, diagnostic, partial));
        } else resolve(stdout);
      });
    });
  }
  async verify(path: string, signal?: AbortSignal): Promise<Verification> {
    return await this.run(['verify', '--', path], '', signal).then(json) as Verification;
  }
  async analyze(path: string, signal?: AbortSignal): Promise<Analysis> {
    const result = json(await this.run(['analyze', path], '', signal));
    if (!object(result) || result.schema !== CAPTURE_SCHEMA) throw new SuiteError('Unsupported capture schema');
    return result as unknown as Analysis;
  }
  /** Inclusive sequence bounds. An empty page ends a scan of a closed capture. */
  async inspectPage(path: string, options: CapturePageOptions = {}): Promise<CaptureEvent[]> {
    const from = sequence(options.from, 'from'), through = sequence(options.through, 'through');
    const limit = sequence(options.limit, 'limit') || 100;
    if (through && through < from) throw new RangeError('through must be at least from');
    const data = await this.run(['inspect', '--format', 'jsonl', '--from-sequence', String(from),
      '--to-sequence', String(through), '--limit', String(limit), '--', path], '', options.signal);
    return lines(data).map(value => {
      if (!object(value) || value.schema !== CAPTURE_SCHEMA || !Number.isSafeInteger(value.sequence)) throw new SuiteError('Invalid capture event');
      return value as unknown as CaptureEvent;
    });
  }
  async *inspect(path: string, options: CapturePageOptions = {}): AsyncGenerator<CaptureEvent> {
    let from = sequence(options.from, 'from');
    const through = sequence(options.through, 'through');
    for (;;) {
      const page = await this.inspectPage(path, { ...options, from, through });
      if (!page.length) return;
      for (const event of page) {
        if (event.sequence < from) throw new SuiteError('Capture sequence did not advance');
        yield event; from = event.sequence + 1;
        if (!Number.isSafeInteger(from) || through && from > through) return;
      }
    }
  }
  /** A finite network scenario may have effects before cancellation. */
  async network(options: NetworkOptions, requests: NetworkRequest[], signal?: AbortSignal): Promise<NetworkResponse[]> {
    profile(options.profileId);
    if (!options.server.trim() || !['device', 'none'].includes(options.auth)) throw new TypeError('Invalid network options');
    const input = requests.map(x => JSON.stringify(x) + '\n').join('');
    if (Buffer.byteLength(input) > MAX_OUTPUT) throw new RangeError('Scenario exceeds SDK limit');
    const args = ['--bedrock-version', options.profileId, 'golem', 'network', '--server', options.server,
      '--auth', options.auth, '--cached-auth-only', `--follow-transfers=${options.followTransfers ?? false}`];
    if (options.capture) args.push('--capture', options.capture);
    const responses = lines(await this.run(args, input, signal));
    for (const r of responses) {
      if (!object(r) || r.schema !== NETWORK_SCHEMA) throw new SuiteError('Unsupported network schema');
      if (!r.ok) throw new SuiteError(String(r.error ?? 'Network scenario failed'), -1, '', responses);
    }
    return responses as NetworkResponse[];
  }
  async captureMcp(path: string, signal?: AbortSignal): Promise<McpClient> {
    return McpClient.openCapture(this.executable, path, signal);
  }
  async networkMcp(options: NetworkOptions, signal?: AbortSignal): Promise<McpClient> {
    profile(options.profileId);
    if (!options.server.trim() || !['device', 'none'].includes(options.auth)) throw new TypeError('Invalid network options');
    return McpClient.openNetwork(this.executable, options, signal);
  }
}

export interface PacketFilter {
  after?: number; through?: number; id?: number; name?: string; direction?: string;
  channel?: string; hop?: number; kind?: string; limit?: number;
}
export interface PacketRow {
  sequence: number; time: string; kind: string; direction: string; hop: number;
  [key: string]: unknown;
}
export interface PacketPage {
  capture_id: string; status: string; events: PacketRow[]; next_after: number; limit_reached: boolean;
}
export interface AgentContract {
  schema: string; mode: string; supported_versions: string[]; bedrock_profile?: BedrockProfile;
  [key: string]: unknown;
}

/** A stdio MCP session restricted to the suite's versioned agent tools. */
export class McpClient {
  private readonly child: ChildProcessWithoutNullStreams;
  private readonly ended: Promise<void>;
  private pending = new Map<number, { resolve: (value: unknown) => void; reject: (reason: unknown) => void; cleanup: () => void }>();
  private nextId = 1;
  private buffer = Buffer.alloc(0);
  private diagnostic = '';
  private closed = false;
  private constructor(executable: string, args: string[]) {
    this.child = spawn(executable, args, { windowsHide: true, stdio: 'pipe' });
    this.ended = new Promise(resolve => this.child.once('close', () => resolve()));
    this.child.stderr.on('data', (chunk: Buffer) => { this.diagnostic = (this.diagnostic + chunk.toString('utf8')).slice(0, MAX_DIAGNOSTIC); });
    this.child.stdout.on('data', (chunk: Buffer) => {
      this.buffer = Buffer.concat([this.buffer, chunk]);
      for (;;) {
        const end = this.buffer.indexOf(10);
        if (end < 0) break;
        if (end > MAX_LINE) { this.fail(new SuiteError('MCP line exceeds limit')); return; }
        const line = this.buffer.subarray(0, end).toString('utf8');
        this.buffer = this.buffer.subarray(end + 1);
        try { this.receive(json(line)); } catch (cause) { this.fail(cause); return; }
      }
      if (this.buffer.length > MAX_LINE) this.fail(new SuiteError('MCP line exceeds limit'));
    });
    this.child.stdin.on('error', cause => this.fail(cause));
    this.child.on('error', cause => this.fail(cause));
    this.child.on('close', code => this.fail(new SuiteError('MCP process closed', code ?? -1, this.diagnostic)));
  }
  static async openCapture(executable: string, path: string, signal?: AbortSignal): Promise<McpClient> {
    if (!path.trim()) throw new TypeError('Capture path is required');
    return McpClient.open(executable, ['golem', 'mcp', '--capture', path], signal);
  }
  static async openNetwork(executable: string, options: NetworkOptions, signal?: AbortSignal): Promise<McpClient> {
    profile(options.profileId);
    if (!options.server.trim() || !['device', 'none'].includes(options.auth)) throw new TypeError('Invalid network options');
    const args = ['--bedrock-version', options.profileId, 'golem', 'mcp', '--server', options.server,
      '--auth', options.auth, `--follow-transfers=${options.followTransfers ?? false}`];
    if (options.capture) args.push('--capture', options.capture);
    return McpClient.open(executable, args, signal);
  }
  private static async open(executable: string, args: string[], signal?: AbortSignal): Promise<McpClient> {
    signal?.throwIfAborted();
    const client = new McpClient(executable, args);
    try {
      const init = await client.request('initialize', { protocolVersion: '2025-11-25', capabilities: {},
        clientInfo: { name: 'bedrock-engineering-suite-sdk', version: '1.0.0' } }, signal);
      if (!object(init) || !['2025-11-25', '2025-06-18', '2025-03-26'].includes(String(init.protocolVersion))) throw new SuiteError('Unsupported MCP protocol');
      client.notify('notifications/initialized', {});
      await client.contract(signal);
      return client;
    } catch (cause) { await client.close(); throw cause; }
  }
  private send(value: unknown): void {
    if (this.closed) throw new SuiteError('MCP client closed');
    this.child.stdin.write(JSON.stringify(value) + '\n');
  }
  private notify(method: string, params: unknown): void { this.send({ jsonrpc: '2.0', method, params }); }
  private receive(value: unknown): void {
    if (!object(value)) throw new SuiteError('Invalid MCP response');
    if (typeof value.method === 'string' && value.id !== undefined) {
      this.send(value.method === 'ping' ? { jsonrpc: '2.0', id: value.id, result: {} } :
        { jsonrpc: '2.0', id: value.id, error: { code: -32601, message: 'Method not supported' } });
      return;
    }
    if (typeof value.id !== 'number') return;
    const entry = this.pending.get(value.id);
    if (!entry) return;
    this.pending.delete(value.id); entry.cleanup();
    if (value.error !== undefined) entry.reject(new SuiteError('MCP JSON-RPC error', -1, '', value.error));
    else entry.resolve(value.result);
  }
  private request(method: string, params: unknown, signal?: AbortSignal): Promise<unknown> {
    signal?.throwIfAborted();
    const id = this.nextId++;
    return new Promise((resolve, reject) => {
      const abort = () => {
        this.pending.delete(id);
        if (!this.closed) this.notify('notifications/cancelled', { requestId: id, reason: 'Caller cancelled' });
        reject(signal?.reason);
      };
      const cleanup = () => signal?.removeEventListener('abort', abort);
      this.pending.set(id, { resolve, reject, cleanup });
      signal?.addEventListener('abort', abort, { once: true });
      try { this.send({ jsonrpc: '2.0', id, method, params }); }
      catch (cause) { this.pending.delete(id); cleanup(); reject(cause); }
    });
  }
  private fail(cause: unknown): void {
    if (this.closed) return;
    this.closed = true;
    for (const p of this.pending.values()) { p.cleanup(); p.reject(cause); }
    this.pending.clear(); this.child.kill();
  }
  private async tool(name: string, args: object, signal?: AbortSignal): Promise<unknown> {
    const response = await this.request('tools/call', { name, arguments: args }, signal);
    if (!object(response)) throw new SuiteError('Invalid MCP tool response');
    if (response.isError) throw new SuiteError('MCP tool failed', -1, '', response);
    return response.structuredContent;
  }
  async contract(signal?: AbortSignal): Promise<AgentContract> {
    const value = await this.tool('agent_contract', {}, signal);
    if (!object(value) || value.schema !== MCP_CONTRACT) throw new SuiteError('Unsupported MCP contract');
    return value as unknown as AgentContract;
  }
  async packetInfo(signal?: AbortSignal): Promise<Record<string, unknown>> {
    const result = await this.tool('packet_info', {}, signal);
    if (!object(result)) throw new SuiteError('Invalid packet info');
    return result;
  }
  async packetFind(filter: PacketFilter = {}, signal?: AbortSignal): Promise<PacketPage> {
    const result = await this.tool('packet_find', filter, signal);
    if (!object(result) || !Array.isArray(result.events) || !Number.isSafeInteger(result.next_after)) throw new SuiteError('Invalid packet page');
    return result as unknown as PacketPage;
  }
  async packetWait(filter: PacketFilter = {}, signal?: AbortSignal): Promise<PacketPage> {
    const result = await this.tool('packet_wait', filter, signal);
    if (!object(result) || !Array.isArray(result.events) || !Number.isSafeInteger(result.next_after)) throw new SuiteError('Invalid packet page');
    return result as unknown as PacketPage;
  }
  async packetGet(sequenceNumber: number, signal?: AbortSignal): Promise<Record<string, unknown>> {
    if (!sequence(sequenceNumber, 'sequence')) throw new RangeError('Sequence must be positive');
    const result = await this.tool('packet_get', { sequence: sequenceNumber }, signal);
    if (!object(result)) throw new SuiteError('Invalid packet result');
    return result;
  }
  async report(signal?: AbortSignal): Promise<Record<string, unknown>> {
    const result = await this.tool('report', {}, signal);
    if (!object(result)) throw new SuiteError('Invalid network report');
    return result;
  }
  async *packets(filter: PacketFilter = {}, signal?: AbortSignal): AsyncGenerator<PacketRow> {
    let after = sequence(filter.after, 'after');
    for (;;) {
      const page = await this.packetFind({ ...filter, after }, signal);
      for (const event of page.events) yield event;
      if (!page.limit_reached || filter.through && page.next_after >= filter.through) return;
      if (page.next_after <= after) throw new SuiteError('MCP cursor did not advance');
      after = page.next_after;
    }
  }
  async connect(profileId: string, signal?: AbortSignal): Promise<Record<string, unknown>> {
    profile(profileId);
    const result = await this.tool('connect_server', { profile_id: profileId }, signal);
    if (!object(result)) throw new SuiteError('Invalid connection result');
    return result;
  }
  async close(): Promise<void> {
    if (!this.closed) {
      this.closed = true;
      for (const p of this.pending.values()) { p.cleanup(); p.reject(new SuiteError('MCP client closed')); }
      this.pending.clear();
      this.child.stdin.end();
    }
    const timer = setTimeout(() => this.child.kill(), 2000); timer.unref();
    try { await this.ended; } finally { clearTimeout(timer); }
  }
}
