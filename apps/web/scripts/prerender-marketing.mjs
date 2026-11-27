import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

// Build-time static SEO prerenderer for /en/index.html and /id/index.html (P5-FE-02)
const distDir = resolve(process.cwd(), "dist");
const baseHtml = readFileSync(resolve(distDir, "index.html"), "utf8");

const PAGES = [
  {
    locale: "en",
    title: "PlanetLogi — Elementary Math Galaxy Adventure (Grades 1–6)",
    description:
      "Bilingual English & Indonesian elementary math platform for Grades 1–6 with Daily Orbit, Space Academy, HOTS Bar Models, Planet Stories, and Brain Galaxy.",
  },
  {
    locale: "id",
    title: "PlanetLogi — Petualangan Galaksi Matematika SD Kelas 1–6",
    description:
      "Platform belajar matematika SD Kelas 1–6 bilingual (Indonesia & Inggris) dengan Orbit Harian, Space Academy, Bar Model HOTS, Cerita Planet, dan Brain Galaxy.",
  },
];

for (const page of PAGES) {
  const seoTags = `
    <title>${page.title}</title>
    <meta name="description" content="${page.description}" />
    <meta property="og:type" content="website" />
    <meta property="og:title" content="${page.title}" />
    <meta property="og:description" content="${page.description}" />
    <meta property="og:site_name" content="PlanetLogi" />
    <link rel="alternate" hreflang="en" href="https://planetlogi.com/en/" />
    <link rel="alternate" hreflang="id" href="https://planetlogi.com/id/" />
    <link rel="alternate" hreflang="x-default" href="https://planetlogi.com/en/" />
  `;
  const rendered = baseHtml
    .replace(/<html lang="[^"]*">/, `<html lang="${page.locale}">`)
    .replace(/<title>.*?<\/title>/s, seoTags.trim());

  const outDir = resolve(distDir, page.locale);
  mkdirSync(outDir, { recursive: true });
  writeFileSync(resolve(outDir, "index.html"), rendered, "utf8");
}

console.log("Prerendered SEO marketing pages: dist/en/index.html, dist/id/index.html");
