import { defineConfig, type Plugin } from 'vite';

// Vite empties dist/ on every build. Put back the tracked .gitkeep that keeps
// `go build` working (web/embed.go), and ignore the build output so it is never
// committed.
function keepDistPlaceholder(): Plugin {
  return {
    name: 'onm-keep-dist-placeholder',
    apply: 'build',
    generateBundle() {
      this.emitFile({ type: 'asset', fileName: '.gitkeep', source: '' });
      this.emitFile({ type: 'asset', fileName: '.gitignore', source: '*\n!.gitkeep\n' });
    },
  };
}

export default defineConfig({
  plugins: [keepDistPlaceholder()],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    // The CSP is `default-src 'self'` (SEC-017): never inline assets as data: URIs.
    assetsInlineLimit: 0,
    sourcemap: false,
  },
});
