import test from "node:test";
import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as path from "node:path";
import * as os from "node:os";
import { pathToFileURL } from "node:url";
import { attachGolemAgent } from "../agent.js";

test("pinned JSPrismarine server exposes the embedded mailbox", {
  skip: !process.env.BDP_GOLEM_TEST_JSPRISMARINE_HOST,
}, async () => {
  const host = path.resolve(process.env.BDP_GOLEM_TEST_JSPRISMARINE_HOST);
  const moduleAt = p => import(pathToFileURL(path.join(host, "node_modules", p)).href);
  const { default: Server } = await moduleAt("@jsprismarine/prismarine/dist/Server.js");
  const { Config } = await moduleAt("@jsprismarine/prismarine/dist/config/Config.js");
  const { Logger } = await moduleAt("@jsprismarine/logger/dist/index.js");
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "golem-jsprismarine-host-"));
  const previous = process.cwd();
  let agent;
  try {
    process.chdir(root);
    const config = new Config();
    const server = new Server({ config, logger: new Logger(config.getLogLevel()) });
    assert.equal(server.getVersion(), "0.30.3");
    agent = attachGolemAgent(server, path.join(root, "mailbox"));
    const ready = JSON.parse(fs.readFileSync(path.join(root, "mailbox", "ready.json")));
    assert.equal(ready.adapter.server.version, "0.30.3");
    assert.deepEqual(server.getSessionManager().getSessions(), []);
    assert.equal(server.hasListeners("playerSpawn"), true);
    await agent.close();
    assert.equal(server.hasListeners("playerSpawn"), false);
  } finally {
    if (agent) await agent.close();
    process.chdir(previous);
    fs.rmSync(root, { recursive: true, force: true });
  }
});
