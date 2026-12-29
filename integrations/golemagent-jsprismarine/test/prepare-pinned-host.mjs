// Test-only workaround for missing exports in the published 0.30.3 package.
// Run only against a disposable installation, never a production server.
import * as fs from "node:fs";
import * as path from "node:path";

if (!process.argv[2]) throw new Error("Pass the disposable host directory");
const file = path.resolve(process.argv[2], "node_modules/@jsprismarine/protocol/package.json");
const pkg = JSON.parse(fs.readFileSync(file, "utf8"));
if (pkg.name !== "@jsprismarine/protocol" || pkg.version !== "0.30.3")
  throw new Error("Unexpected protocol package");
pkg.exports["./*"] = { import: "./dist/*.js" };
fs.writeFileSync(file, JSON.stringify(pkg, null, 2) + "\n");
