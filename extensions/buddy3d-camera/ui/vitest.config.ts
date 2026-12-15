import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vitest/config';

// The tests run in Node. The Svelte plugin compiles the runes of a
// `.svelte.ts` store; a test that needs the DOM would need the browser lane
// the core's modules use.
export default defineConfig({
  plugins: [svelte()],
  test: { include: ['src/**/*.test.ts'], environment: 'node' },
});
