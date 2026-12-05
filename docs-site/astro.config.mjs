import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import starlightLinksValidator from 'starlight-links-validator';

const SITE_URL = 'https://sdelrio.github.io';
const BASE_PATH = '/fg-char-extract';

export default defineConfig({
  site: SITE_URL,
  base: BASE_PATH,
  integrations: [
    starlight({
      title: 'FG Character Extractor',
      description:
        'Go CLI tool that extracts individual character sheets from Fantasy Grounds db.xml campaign files.',
      pagination: false, // disables next/prev links globally
      favicon: '/favicon.svg',
      logo: {
        src: './src/assets/logo.svg',
        alt: 'FG Character Extractor logo',
        replacesTitle: true,
      },
      editLink: {
        baseUrl:
          'https://github.com/sdelrio/fg-char-extract/edit/main/docs-site/src/content/docs/',
      },
      social: [
        {
          icon: 'github',
          label: 'GitHub',
          href: 'https://github.com/sdelrio/fg-char-extract',
        },
      ],
      customCss: ['./src/styles/custom.css'],
      components: {
        ThemeProvider: './src/components/ThemeProvider.astro',
        Header: './src/components/Header.astro',
        Footer: './src/components/Footer.astro',
      },
      head: [
        {
          tag: 'link',
          attrs: { rel: 'preconnect', href: 'https://fonts.googleapis.com' },
        },
        {
          tag: 'link',
          attrs: {
            rel: 'preconnect',
            href: 'https://fonts.gstatic.com',
            crossorigin: true,
          },
        },
        {
          tag: 'link',
          attrs: {
            rel: 'stylesheet',
            href: 'https://fonts.googleapis.com/css2?family=Roboto:wght@400;500;700&display=swap',
          },
        },
      ],
      plugins: [starlightLinksValidator()],
      sidebar: [
        { label: 'Home', link: '/' },
        {
          label: 'Get Started',
          items: [
            { label: 'Introduction', link: '/introduction/' },
            { label: 'Installation', link: '/installation/' },
            { label: 'Quickstart', link: '/quickstart/' },
          ],
        },
        {
          label: 'Usage',
          items: [
            { label: 'Command Reference', link: '/command-reference/' },
            { label: 'Output Format', link: '/output-format/' },
            { label: 'Usage Examples', link: '/usage-examples/' },
          ],
        },
        {
          label: 'Development',
          items: [
            { label: 'Building the Project', link: '/building-the-project/' },
            { label: 'Testing Guide', link: '/testing-guide/' },
            { label: 'Contributing Guide', link: '/contributing-guide/' },
          ],
        },
      ],
    }),
  ],
});
