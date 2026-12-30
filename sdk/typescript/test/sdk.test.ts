import test from 'node:test';
import assert from 'node:assert/strict';
import { join } from 'node:path';
import { SuiteClient, SuiteError, MCP_CONTRACT } from '../src/index.ts';

const exe = process.env.BES_SDK_TEST_SUITE;
const capture = process.env.BES_SDK_TEST_CAPTURE;
const live = process.env.BES_SDK_TEST_LIVE;

test('requires an explicitly selected executable and profile', async () => {
  assert.throws(() => new SuiteClient(' '), TypeError);
  const client = new SuiteClient('missing-executable');
  await assert.rejects(client.network({ server: '127.0.0.1:19132', profileId: '', auth: 'none' }, []), TypeError);
  await assert.rejects(client.inspectPage('fixture', { from: 5, through: 2 }), RangeError);
  const controller = new AbortController(); controller.abort();
  await assert.rejects(client.verify('fixture', controller.signal), { name: 'AbortError' });
  await assert.rejects(client.verify('fixture'), SuiteError);
});

test('offline network CLI and MCP use the exact profile', { skip: !exe || !process.env.BES_SDK_TEST_SERVER }, async () => {
  const client = new SuiteClient(exe!);
  const options = { server: process.env.BES_SDK_TEST_SERVER!, profileId: process.env.BES_SDK_TEST_PROFILE!,
    auth: 'none' as const, capture: join(process.env.BES_SDK_TEST_NETWORK_DIR!, 'cli') };
  const responses = await client.network(options, [{ op: 'report' }, { op: 'quit' }], AbortSignal.timeout(60000));
  assert.equal(responses[0].id, 'connect');
  assert.ok(responses.every(r => r.ok));
  const mcp = await client.networkMcp({ ...options, capture: join(process.env.BES_SDK_TEST_NETWORK_DIR!, 'mcp') });
  try {
    assert.equal((await mcp.contract()).bedrock_profile?.profile_id, options.profileId);
    assert.equal((await mcp.connect(options.profileId, AbortSignal.timeout(60000))).spawned, true);
    assert.equal((await mcp.report()).spawned, true);
  } finally { await mcp.close(); }
});

test('versioned CLI and MCP capture contracts', { skip: !exe || !capture || !live }, async () => {
  const client = new SuiteClient(exe!);
  const verified = await client.verify(capture!);
  assert.equal(verified.events, 3);
  assert.equal((await client.analyze(capture!)).capture_id, verified.capture_id);
  const events = [];
  for await (const event of client.inspect(capture!, { limit: 1 })) events.push(event);
  assert.deepEqual(events.map(e => e.sequence), [1, 2, 3]);
  const mcp = await client.captureMcp(capture!);
  try {
    assert.equal((await mcp.contract()).schema, MCP_CONTRACT);
    assert.equal((await mcp.packetInfo()).last_sequence, 3);
    const rows = [];
    for await (const row of mcp.packets({ limit: 1 })) rows.push(row);
    assert.deepEqual(rows.map(r => r.sequence), [1, 2, 3]);
    assert.equal((await mcp.packetGet(1)).withheld, 'packet data disabled at launch');
  } finally { await mcp.close(); }
  const waiting = await client.captureMcp(live!);
  try {
    await assert.rejects(waiting.packetWait({ after: 3 }, AbortSignal.timeout(150)), { name: 'TimeoutError' });
    assert.equal((await waiting.packetInfo()).last_sequence, 3);
  } finally { await waiting.close(); }
});
