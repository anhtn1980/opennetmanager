// Runs Redocly lint and fails on any finding: Redocly itself exits 0 on
// warnings, and the contract allows none (SPEC-005 §3.7).
import { spawnSync } from "node:child_process";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const pkg = require.resolve("@redocly/cli/package.json");
const cli = join(dirname(pkg), require(pkg).bin.redocly);
const root = fileURLToPath(new URL("../..", import.meta.url));
const args = [cli, "lint", "api/openapi.yaml", "--config", "api/redocly.yaml"];
const env = { ...process.env, REDOCLY_TELEMETRY: "off", REDOCLY_SUPPRESS_UPDATE_NOTICE: "true" };

const run = spawnSync(process.execPath, [...args, "--format=json"], { cwd: root, env, encoding: "utf8", maxBuffer: 1 << 26 });
let totals;
try {
  ({ totals } = JSON.parse(run.stdout));
} catch {
  console.error(run.stdout, run.stderr, run.error ?? "");
  process.exit(1);
}
if (run.status !== 0 || totals.errors || totals.warnings) {
  spawnSync(process.execPath, args, { cwd: root, env, stdio: "inherit" });
  console.error(`redocly: ${totals.errors} errors, ${totals.warnings} warnings`);
  process.exit(1);
}
console.log("redocly: 0 errors, 0 warnings");
