import { defineConfig } from 'vitest/config';

// Tests run in Node. A test that needs a DOM selects it per file with a
// `// @vitest-environment <name>` comment after adding that package.
export default defineConfig({
  test: {
    environment: 'node',
    include: ['src/**/*.test.{ts,tsx}', 'scripts/**/*.test.mjs'],
    testTimeout: 30_000,
  },
});
