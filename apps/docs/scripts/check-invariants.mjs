import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const errors = [];

function readText(rel) {
  const full = path.join(root, rel);
  if (!fs.existsSync(full)) {
    errors.push(`Missing required file: ${rel}`);
    return "";
  }
  return fs.readFileSync(full, "utf8");
}

function walkFiles(dir, exts) {
  const out = [];
  if (!fs.existsSync(dir)) return out;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      out.push(...walkFiles(full, exts));
    } else if (!exts || exts.some((e) => entry.name.endsWith(e))) {
      out.push(full);
    }
  }
  return out;
}

// 1. astro.config.ts: defineNimbusConfig + non-placeholder site
const astroConfig = readText("astro.config.ts");
if (astroConfig) {
  if (!astroConfig.includes("defineNimbusConfig")) {
    errors.push("astro.config.ts must call defineNimbusConfig(...)");
  }
  const siteMatch = astroConfig.match(/site:\s*["'`]([^"'`]+)["'`]/);
  if (!siteMatch || /example\.com|CHANGE_ME|localhost/i.test(siteMatch[1])) {
    errors.push("astro.config.ts must configure a real production 'site' URL");
  }
}

// 2. BaseLayout.astro: keep <AgentDirective /> and <WebMCP />
const baseLayout = readText("src/layouts/BaseLayout.astro");
if (baseLayout) {
  if (!baseLayout.includes("<AgentDirective")) {
    errors.push("src/layouts/BaseLayout.astro must render <AgentDirective />");
  }
  if (!baseLayout.includes("<WebMCP")) {
    errors.push("src/layouts/BaseLayout.astro must render <WebMCP />");
  }
}

// 3. Required AI/SEO routes exist
const requiredRoutes = [
  "src/pages/llms.txt.ts",
  "src/pages/robots.txt.ts",
  "src/pages/[...slug]/index.md.ts",
  "src/pages/og.png.ts",
  "src/pages/og/[...slug].ts",
];
for (const route of requiredRoutes) {
  if (!fs.existsSync(path.join(root, route))) {
    errors.push(`Missing required Nimbus route: ${route}`);
  }
}

// 4. Never import .mdx files directly (must use <Render file="..." />)
const srcFiles = walkFiles(path.join(root, "src"), [".astro", ".ts", ".tsx", ".js", ".mjs", ".mdx"]);
const mdxImportRe = /^\s*import\s+[^;\n]+from\s+["'][^"']+\.mdx["']/m;
for (const file of srcFiles) {
  const content = fs.readFileSync(file, "utf8");
  if (mdxImportRe.test(content)) {
    const rel = path.relative(root, file);
    errors.push(`${rel}: do not import .mdx files directly; use <Render file="..." />`);
  }
}

// 4b. Frontmatter title renders the page <h1>; forbid duplicate body `# ` H1 in docs/*.mdx
const docsMdxFiles = walkFiles(path.join(root, "src/content/docs"), [".mdx"]);
for (const file of docsMdxFiles) {
  const content = fs.readFileSync(file, "utf8");
  const fmMatch = content.match(/^---\r?\n[\s\S]*?\r?\n---\r?\n([\s\S]*)$/);
  const body = fmMatch ? fmMatch[1] : content;
  // Strip fenced code blocks before checking for markdown H1 headings
  const bodyNoCode = body.replace(/^```[\s\S]*?^```/gm, "");
  if (/^#\s+/m.test(bodyNoCode)) {
    const rel = path.relative(root, file);
    errors.push(`${rel}: duplicate H1 (# Heading) in body; frontmatter 'title' already renders <h1>`);
  }
}

// 5. wrangler.jsonc static deploy config
const wranglerRaw = readText("wrangler.jsonc");
if (wranglerRaw) {
  const stripped = wranglerRaw.replace(/^\s*\/\/.*$/gm, "");
  try {
    const cfg = JSON.parse(stripped);
    if (!cfg.name) errors.push("wrangler.jsonc must define 'name'");
    if (!cfg.compatibility_date) errors.push("wrangler.jsonc must define 'compatibility_date'");
    if (astroConfig.includes('output: "static"')) {
      if (cfg.assets?.directory !== "./dist") {
        errors.push('wrangler.jsonc static output requires assets.directory === "./dist"');
      }
      if (cfg.assets?.not_found_handling !== "404-page") {
        errors.push('wrangler.jsonc static output requires assets.not_found_handling === "404-page"');
      }
    }
  } catch (err) {
    errors.push(`wrangler.jsonc failed to parse: ${err.message}`);
  }
}

// 6. Registry hygiene: transitive dep lib/cn.ts exists; warn on unused src/components/ui/<slug>/
const warnings = [];
if (!fs.existsSync(path.join(root, "src/lib/cn.ts"))) {
  errors.push("Missing required UI transitive dependency: src/lib/cn.ts");
}
const uiRoot = path.join(root, "src/components/ui");
if (fs.existsSync(uiRoot)) {
  const fileContents = new Map(srcFiles.map((f) => [f, fs.readFileSync(f, "utf8")]));
  for (const entry of fs.readdirSync(uiRoot, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue;
    const slug = entry.name;
    const ownDir = path.join(uiRoot, slug) + path.sep;
    let used = false;
    for (const [f, content] of fileContents.entries()) {
      if (f.startsWith(ownDir)) continue;
      if (content.includes(`ui/${slug}`) || content.includes(`../${slug}`)) {
        used = true;
        break;
      }
    }
    if (!used) {
      warnings.push(`Unused UI registry component: src/components/ui/${slug} is not imported anywhere in src/`);
    }
  }
}

if (warnings.length > 0) {
  console.warn("apps/docs invariant warnings:");
  for (const w of warnings) console.warn(`  - ${w}`);
}

if (errors.length > 0) {
  console.error("apps/docs invariant checks failed:");
  for (const e of errors) console.error(`  - ${e}`);
  process.exit(1);
}

console.log("apps/docs invariant checks passed.");
