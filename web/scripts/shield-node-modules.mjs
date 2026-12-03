// Some npm packages ship Go sources (for example flatted). A go.mod inside
// node_modules makes it a separate module, so `go vet ./...`, `go test ./...`,
// golangci-lint and `go mod tidy` of this repository skip it.
import { existsSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const nodeModules = fileURLToPath(new URL('../node_modules/', import.meta.url));

if (existsSync(nodeModules)) {
  writeFileSync(`${nodeModules}go.mod`, 'module onm-web-node-modules-ignored\n');
}
