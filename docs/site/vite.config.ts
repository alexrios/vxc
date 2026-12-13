import { readFileSync } from 'node:fs';
import { platformScript } from './src/platform.ts';
import { reactRouter } from '@react-router/dev/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';
import { fumadocsMdx } from 'fumadocs-mdx/vite';

export default defineConfig({
  plugins: [
    fumadocsMdx(), tailwindcss(), reactRouter(),
    {
      name: 'vxc-platform',
      configureServer(server) {
        if (!process.env.VXC_CHRISTMAS) return;
        server.middlewares.use('/platform.js', (_req, res) => {
          res.setHeader('Content-Type', 'text/javascript; charset=utf-8');
          res.setHeader('Cache-Control', 'no-cache');
          res.end(platformScript(readFileSync('public/platform.js', 'utf8'), process.env.VXC_CHRISTMAS));
        });
      },
    },
  ],
  resolve: {
    tsconfigPaths: true,
  },
});
