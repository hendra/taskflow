import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

export default defineConfig({
  integrations: [
    starlight({
      title: 'TaskFlow Docs',
      sidebar: [
        { label: 'Overview', slug: 'index' },
        { label: 'Getting Started', slug: 'getting-started' },
        { label: 'API', slug: 'api' },
        { label: 'Operations', slug: 'operations' },
      ],
    }),
  ],
});
