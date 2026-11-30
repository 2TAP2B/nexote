import { defineConfig } from '@rspress/core';

export default defineConfig({
  root: 'docs',
  base: '/nexote/',
  title: 'Nexote',
  description:
    'Obsidian-style markdown notes: a local editor on Android, your own server in any browser, or both, synced.',
  icon: '/logo.svg',
  logo: '/logo.svg',
  logoText: 'Nexote',
  globalStyles: `${process.cwd()}/docs/docs/styles.css`,
  // Screenshots zoom on click; a linked image (the Obtainium badge) must
  // follow its link instead.
  mediumZoom: { selector: '.rspress-doc img:not(a img)' },
  themeConfig: {
    socialLinks: [
      {
        icon: 'github',
        mode: 'link',
        content: 'https://github.com/2TAP2B/nexote',
      },
    ],
    editLink: {
      docRepoBaseUrl: 'https://github.com/2TAP2B/nexote/tree/main/docs/docs',
    },
    footer: {
      message: 'Nexote is free software, licensed under the AGPL-3.0.',
    },
  },
});
