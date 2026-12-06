import { defineConfig } from 'astro/config';
import { readFileSync } from 'node:fs';
import starlight from '@astrojs/starlight';
import starlightLinksValidator from 'starlight-links-validator';
import starlightVersions from 'starlight-versions';

const SITE_URL = 'https://sdelrio.github.io';
const BASE_PATH = '/fg-char-extract';

/** Archived docs, newest first. The release automation updates this JSON file. */
const docsVersions = JSON.parse(
  readFileSync(new URL('./src/lib/docs-versions.json', import.meta.url), 'utf8'),
);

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
          'https://github.com/sdelrio/fg-char-extract/edit/main/docs-site/',
      },
      social: [
        {
          icon: 'github',
          label: 'GitHub',
          href: 'https://github.com/sdelrio/fg-char-extract',
        },
      ],
      customCss: ['./src/styles/custom.css', './src/styles/fg-char-extract.css'],
      components: {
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
            href: 'https://fonts.googleapis.com/css2?family=Lato:ital,wght@0,300;0,400;0,700;0,900;1,400;1,700&family=Poppins:ital,wght@0,400;0,700;0,900;1,400;1,700&display=swap',
          },
        },
      ],
      plugins: [
        // Canary (current `main`) stays at `/`; released snapshots live under
        // their slug. This list and version-url.ts both read docs-versions.json
        // so the release automation updates one file (#54, D-50).
        starlightVersions({
          current: { label: 'Canary' },
          versions: docsVersions.map((version) => ({ ...version, redirect: 'root' })),
          exclude: ['404.mdx'],
        }),
        starlightLinksValidator(),
      ],
      sidebar: [
        { label: 'Home', link: '/' },
        {
          label: 'Archive',
          items: docsVersions.map((version) => ({
            label: version.label,
            link: `/${version.slug}/`,
          })),
        },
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
