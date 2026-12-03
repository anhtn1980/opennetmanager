// Prism mock of api/openapi.yaml (ADR-007).
//   node mock.mjs          serve on http://127.0.0.1:4010 until interrupted
//   node mock.mjs --smoke  start, send one request, check the answer, stop
// PORT overrides the port.
import { spawn } from "node:child_process";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const pkg = require.resolve("@stoplight/prism-cli/package.json");
const cli = join(dirname(pkg), require(pkg).bin.prism);
const root = fileURLToPath(new URL("../..", import.meta.url));
const smoke = process.argv.includes("--smoke");
const port = process.env.PORT || "4010";

const prism = spawn(process.execPath, [cli, "mock", "api/openapi.yaml", "--host", "127.0.0.1", "--port", port], {
  cwd: root,
  stdio: "inherit",
});

if (!smoke) {
  prism.on("exit", (code) => process.exit(code ?? 1));
} else {
  const url = `http://127.0.0.1:${port}/health`;
  let failure = "no answer within 60 s";
  for (const deadline = Date.now() + 60_000; Date.now() < deadline && prism.exitCode === null; await sleep(500)) {
    let res;
    try {
      res = await fetch(url, { signal: AbortSignal.timeout(5000) });
    } catch {
      continue; // not listening yet
    }
    const body = await res.text();
    failure = res.status === 200 && body.includes('"status"') ? "" : `unexpected answer ${res.status}: ${body}`;
    if (!failure) console.log(`mock smoke: GET /health -> ${res.status} ${body}`);
    break;
  }
  if (prism.exitCode !== null) failure = `prism exited with code ${prism.exitCode}`;
  prism.kill();
  if (failure) console.error(`mock smoke failed: ${failure}`);
  process.exit(failure ? 1 : 0);
}
