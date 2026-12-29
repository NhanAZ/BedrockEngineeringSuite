import { SuiteClient } from '../src/index.ts';

const [executable, capture] = process.argv.slice(2);
if (!executable || !capture) throw new Error('usage: capture.ts SUITE CAPTURE');
const client = new SuiteClient(executable);
const signal = AbortSignal.timeout(30_000);
const verified = await client.verify(capture, signal);
console.log(`Verified ${verified.events} events`);
const mcp = await client.captureMcp(capture, signal);
try {
  for await (const row of mcp.packets({ limit: 1 }, signal)) console.log(row.sequence, row.kind);
} finally { await mcp.close(); }
