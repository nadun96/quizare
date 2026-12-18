import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { readFileSync } from 'node:fs';
import { defineConfig } from 'vitest/config';

const backend = process.env.QP_BACKEND ?? 'http://127.0.0.1:8080';

const version = JSON.parse(readFileSync(new URL('./package.json', import.meta.url), 'utf8')).version;

export default defineConfig({
	define: { __APP_VERSION__: JSON.stringify(version) }, // src/lib/version.ts
	plugins: [tailwindcss(), sveltekit()],
	server: {
		// The docs import ../DECISIONS.md from the repository root.
		fs: { allow: ['..'] },
		// Same-origin in development so the __Host- cookie and Origin checks work.
		proxy: {
			'/api': { target: backend, changeOrigin: false },
			'/beacon': { target: backend, changeOrigin: false },
			'/ws': { target: backend, ws: true, changeOrigin: false }
		}
	},
	// Component tests mount Svelte in jsdom, so they need its browser build.
	resolve: process.env.VITEST ? { conditions: ['browser'] } : undefined,
	test: { include: ['src/**/*.test.ts'], environment: 'jsdom', setupFiles: ['src/test-setup.ts'] }
});
