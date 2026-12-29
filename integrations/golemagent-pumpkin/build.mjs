import * as fs from "node:fs/promises";
import * as path from "node:path";
import { fileURLToPath } from "node:url";
import * as esbuild from "esbuild";
import { componentize } from "componentize-qjs";

const root = path.dirname(fileURLToPath(import.meta.url));
const build = path.join(root, "build");
const api = path.join(root, "node_modules/@pumpkinmc/pumpkin-api-ts/wit/v0.2");
await fs.mkdir(build, { recursive: true });
const wit = await fs.mkdtemp(path.join(build, "wit-"));
await fs.cp(api, wit, { recursive: true });
for (const name of ["filesystem", "clocks", "random"]) {
  const dir = path.join(wit, "deps", name);
  await fs.mkdir(dir, { recursive: true });
  await fs.copyFile(path.join(root, "wasi", name + ".wit"), path.join(dir, name + ".wit"));
}
const pluginWit = path.join(wit, "plugin.wit");
const definition = await fs.readFile(pluginWit, "utf8");
const marker = "world plugin {";
if (!definition.includes(marker)) throw new Error("Unexpected Pumpkin WIT");
await fs.writeFile(pluginWit, definition.replace(marker, marker + `
    import wasi:filesystem/types@0.3.0;
    import wasi:filesystem/preopens@0.3.0;
    import wasi:clocks/monotonic-clock@0.3.0;
    import wasi:random/random@0.3.0;`));
const bundle = path.join(build, "plugin.js");
await esbuild.build({
  entryPoints: [path.join(root, "src/plugin.js")], bundle: true, outfile: bundle,
  format: "esm", target: "es2022", external: ["pumpkin:plugin/*", "wasi:*"],
});
const { component } = await componentize({
  worldName: "plugin", witPath: wit, jsSource: await fs.readFile(bundle, "utf8"),
  optSize: true, sync: false, minify: true,
});
await fs.writeFile(path.join(build, "GolemAgentPumpkin.wasm"), component);
