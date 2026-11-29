import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

// Build localized metadata shells for the landing route; content remains client-rendered.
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
    <link rel="alternate" hreflang="en" href="https://planetlogi.com/en/landing" />
    <link rel="alternate" hreflang="id" href="https://planetlogi.com/id/landing" />
    <link rel="alternate" hreflang="x-default" href="https://planetlogi.com/en/landing" />
  `;
  const rendered = baseHtml
    .replace(/<html lang="[^"]*">/, `<html lang="${page.locale}">`)
    .replace(/<meta\s+name="description"\s+content="[^"]*"\s*\/>/, "")
    .replace(/<title>.*?<\/title>/s, seoTags.trim());

  const outDir = resolve(distDir, page.locale, "landing");
  mkdirSync(outDir, { recursive: true });
  writeFileSync(resolve(outDir, "index.html"), rendered, "utf8");
}

console.log("Generated landing metadata shells: dist/en/landing/index.html, dist/id/landing/index.html");
