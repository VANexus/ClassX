import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const HARD_MAX_LINES = 600;
const WARN_LINES = 400;

const IGNORE_DIRS = new Set([
  "node_modules",
  ".git",
  ".next",
  "dist",
  "out",
  "build",
  "target",
  ".local-workspace",
]);

// Permanent single-source CSS files allowed in the repository.
const ALLOWED_CSS_FILES = new Set(["app/globals.css", "packages/design-system/src/tokens.css"]);

// Frozen shrinking legacy allowlist for untouched *.module.css files.
// Tracked in docs/guides/frontend-migration-todo.md — NEVER add entries or raise caps.
const LEGACY_CSS_MODULES_MAX_LINES = new Map([
  ["app/admin/admin.module.css", 257],
  ["app/connect/connect.module.css", 161],
  ["app/courses/courses.module.css", 341],
  ["app/login/login.module.css", 103],
  ["app/plan/plan.module.css", 269],
  ["app/terminal.module.css", 425],
  ["components/NavShell.module.css", 59],
  ["components/VolunteerWorkbench.module.css", 105],
  ["components/WeeklyTimetable.module.css", 84],
  ["components/reputation.module.css", 193],
]);

// Frozen shrinking allowlist for oversized TS/TSX files (> 600 lines).
const LEGACY_MAX_LINES_ALLOWLIST = new Map([
  ["app/admin/reputation/ReputationCmsClient.tsx", 892],
  ["app/courses/CoursesClient.tsx", 825],
]);

// Single-source environment variable modules.
const RAW_ENV_ALLOWLIST = new Set(["lib/env.ts", "lib/server/env.ts"]);

// Frozen shrinking allowlists for CBR-MAW / Next.js 16 design & component gates.
const LEGACY_HEX_ALLOWLIST = new Set(["components/NavShell.tsx"]);
const LEGACY_RGB_HSL_ALLOWLIST = new Set([
  "app/admin/jobs/JobsAdminClient.tsx",
  "app/admin/reputation/ReputationCmsClient.tsx",
  "app/admin/schedule/ScheduleClient.tsx",
  "app/admin/users/UsersClient.tsx",
  "components/ConfirmReasonDialog.tsx",
  "components/NavShell.tsx",
]);
const LEGACY_RADIX_ALLOWLIST = new Set([
  "app/admin/jobs/JobsAdminClient.tsx",
  "app/admin/reputation/ReputationCmsClient.tsx",
  "app/admin/users/UsersClient.tsx",
  "app/plan/PlanClient.tsx",
  "components/ConfirmReasonDialog.tsx",
  "components/ReputationModalShell.tsx",
]);
const LEGACY_SELECT_ALLOWLIST = new Set([
  "app/admin/aliases/AliasesClient.tsx",
  "app/admin/audit/AuditClient.tsx",
  "app/admin/jobs/JobsAdminClient.tsx",
  "app/admin/reputation/ReputationCmsClient.tsx",
  "app/admin/schedule/ScheduleClient.tsx",
  "app/admin/users/UsersClient.tsx",
  "app/courses/CourseFilters.tsx",
  "app/plan/PlanClient.tsx",
  "components/SmartRecommenderPanel.tsx",
]);
const LEGACY_COLLAPSE_ALLOWLIST = new Set([
  "app/connect/ConnectClient.tsx",
  "app/courses/CourseFilters.tsx",
  "app/login/LoginClient.tsx",
]);
const LOCAL_STORAGE_ALLOWLIST = new Set(["app/layout.tsx", "components/Appearance.tsx"]);
const IMG_ALLOWLIST = new Set(["app/connect/ConnectClient.tsx", "app/login/LoginClient.tsx"]);

const COLLAPSE_IMPORT_RE =
  /import\s*\{[\s\S]*?\bCollapse\b[\s\S]*?\}\s*from\s*['"]@socl-x\/design-system['"]/;
const TW_PALETTE_RE =
  /(?:bg|text|border|ring|fill|stroke|from|via|to)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}/;
const HEX_RE = /#[0-9a-fA-F]{3,8}\b/;
const RGB_HSL_RE = /\b(?:rgba?|hsla?)\(/;
const ARB_TEXT_RE = /\btext-\[\d+(?:px|rem|em)\]/;
const ARB_Z_RE = /\bz-\[-?\d+\]/;
const USE_CLIENT_RE = /^\s*['"]use client['"]/;

const violations = [];
const warnings = [];
const seen = {
  cssModules: new Set(),
  maxLines: new Set(),
  hex: new Set(),
  rgbHsl: new Set(),
  radix: new Set(),
  select: new Set(),
  collapse: new Set(),
  img: new Set(),
};

function stripComments(src) {
  return src.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/.*$/gm, "");
}

function toRel(full) {
  return path.relative(ROOT, full).replace(/\\/g, "/");
}

function walkRepo(dir) {
  if (!fs.existsSync(dir)) return;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (IGNORE_DIRS.has(entry.name)) continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      walkRepo(full);
      continue;
    }
    const rel = toRel(full);

    // 1. Zero .html gate across the entire repository
    if (entry.name.endsWith(".html")) {
      violations.push(`${rel}: .html file forbidden (Next.js App Router only; fixtures use .fixture)`);
      continue;
    }

    // 2. Single-source CSS + frozen shrinking legacy *.module.css gate
    if (entry.name.endsWith(".css")) {
      if (ALLOWED_CSS_FILES.has(rel)) continue;
      const cap = LEGACY_CSS_MODULES_MAX_LINES.get(rel);
      if (cap === undefined) {
        violations.push(
          `${rel}: new .css/.module.css file forbidden (use Tailwind v4 + @socl-x/design-system tokens)`,
        );
        continue;
      }
      seen.cssModules.add(rel);
      const lines = fs.readFileSync(full, "utf8").split("\n").length;
      if (lines > cap) {
        violations.push(`${rel}: legacy .module.css grew from ${cap} to ${lines} lines (shrinking only)`);
      }
      continue;
    }

    // 3. Docs stale reference gate
    if (rel.startsWith("docs/") && entry.name.endsWith(".md")) {
      const content = fs.readFileSync(full, "utf8");
      if (content.includes("architecture-review.html")) {
        violations.push(`${rel}: stale reference to deleted docs/architecture-review.html`);
      }
      if (/recon\/pages\/[^\s)`"]+\.html/.test(content)) {
        violations.push(`${rel}: stale reference to deleted recon/pages/*.html`);
      }
    }
  }
}

function walkCode(dir) {
  if (!fs.existsSync(dir)) return;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (IGNORE_DIRS.has(entry.name)) continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      walkCode(full);
      continue;
    }
    if (
      !/\.(ts|tsx)$/.test(entry.name) ||
      /\.(test|spec)\.(ts|tsx)$/.test(entry.name) ||
      entry.name.endsWith(".d.ts")
    ) {
      continue;
    }

    const rel = toRel(full);
    const content = fs.readFileSync(full, "utf8");
    const codeOnly = stripComments(content);
    const lines = content.split("\n").length;

    // 4. Single-file line limit (600 hard cap / 400 soft warn)
    const legacyCap = LEGACY_MAX_LINES_ALLOWLIST.get(rel);
    if (legacyCap !== undefined) {
      if (lines > legacyCap) {
        violations.push(`${rel}: ${lines} lines exceeds frozen legacy cap ${legacyCap}`);
      } else if (lines <= HARD_MAX_LINES) {
        warnings.push(
          `${rel}: now ${lines} lines (<= ${HARD_MAX_LINES}); remove from LEGACY_MAX_LINES_ALLOWLIST`,
        );
      }
      seen.maxLines.add(rel);
    } else if (lines > HARD_MAX_LINES) {
      violations.push(`${rel}: ${lines} lines (hard limit ${HARD_MAX_LINES})`);
    } else if (lines > WARN_LINES) {
      warnings.push(`${rel}: ${lines} lines (soft warn > ${WARN_LINES})`);
    }

    // 5. Single-source environment variable gate
    if (!RAW_ENV_ALLOWLIST.has(rel) && /\b(process\.env|import\.meta\.env)\b/.test(codeOnly)) {
      violations.push(
        `${rel}: raw process.env / import.meta.env forbidden (use lib/env.ts or lib/server/env.ts)`,
      );
    }

    // 6. Next.js 16 RSC / Client boundary gates
    if (rel.startsWith("app/") && (entry.name === "page.tsx" || entry.name === "layout.tsx")) {
      if (USE_CLIENT_RE.test(content)) {
        violations.push(
          `${rel}: route entry (${entry.name}) must remain a Server Component (no "use client")`,
        );
      }
    }
    if (
      USE_CLIENT_RE.test(content) &&
      /from\s+['"](?:@\/lib\/server\/|\.\.?\/.*lib\/server\/)/.test(codeOnly)
    ) {
      violations.push(`${rel}: "use client" module must not import from lib/server/*`);
    }
    if (rel.startsWith("lib/server/") && !/import\s+['"]server-only['"]/.test(codeOnly)) {
      violations.push(`${rel}: lib/server/* module must include import "server-only"`);
    }

    // 7. CBR-MAW design system & UI hard rules (business code: app/ and components/)
    if (rel.startsWith("app/") || rel.startsWith("components/")) {
      if (HEX_RE.test(codeOnly)) {
        if (LEGACY_HEX_ALLOWLIST.has(rel)) {
          seen.hex.add(rel);
        } else {
          violations.push(`${rel}: raw hex color forbidden (use var(--...) tokens)`);
        }
      }
      if (RGB_HSL_RE.test(codeOnly)) {
        if (LEGACY_RGB_HSL_ALLOWLIST.has(rel)) {
          seen.rgbHsl.add(rel);
        } else {
          violations.push(`${rel}: raw rgb()/hsl() color forbidden (use var(--...) tokens)`);
        }
      }
      if (TW_PALETTE_RE.test(codeOnly)) {
        violations.push(`${rel}: Tailwind color palette class forbidden (use var(--...) tokens)`);
      }
      if (ARB_TEXT_RE.test(codeOnly)) {
        violations.push(`${rel}: arbitrary text-[...] font size forbidden (use text-meta..text-display)`);
      }
      if (ARB_Z_RE.test(codeOnly)) {
        violations.push(`${rel}: arbitrary z-[...] forbidden (use z-[var(--z-sticky|overlay|modal|toast)])`);
      }
      if (/[\s'"`]h-screen\b/.test(codeOnly)) {
        violations.push(`${rel}: h-screen forbidden (use h-dvh or h-full)`);
      }
      if (/from\s+['"](?:radix-ui|@radix-ui\/)/.test(codeOnly)) {
        if (LEGACY_RADIX_ALLOWLIST.has(rel)) {
          seen.radix.add(rel);
        } else {
          violations.push(`${rel}: direct radix-ui/@radix-ui/* import forbidden (use @socl-x/design-system)`);
        }
      }
      if (/<select[\s>]/.test(codeOnly)) {
        if (LEGACY_SELECT_ALLOWLIST.has(rel)) {
          seen.select.add(rel);
        } else {
          violations.push(`${rel}: native <select> forbidden (use @socl-x/design-system <Select>)`);
        }
      }
      if (/\.animate\s*\(/.test(codeOnly)) {
        violations.push(`${rel}: element.animate() forbidden (use CSS transitions, tw-animate-css, or gsap)`);
      }
      if (/grid-rows-\[[^\]]*\b(?:0fr|1fr)\b/.test(codeOnly)) {
        violations.push(
          `${rel}: manual grid-rows collapse forbidden (use <Collapse> from @socl-x/design-system)`,
        );
      }
      if (/\baria-expanded\b/.test(codeOnly) && !COLLAPSE_IMPORT_RE.test(content)) {
        if (LEGACY_COLLAPSE_ALLOWLIST.has(rel)) {
          seen.collapse.add(rel);
        } else {
          violations.push(`${rel}: aria-expanded without <Collapse> from @socl-x/design-system`);
        }
      }
      if (/\blocalStorage\b/.test(codeOnly) && !LOCAL_STORAGE_ALLOWLIST.has(rel)) {
        violations.push(`${rel}: direct localStorage forbidden outside theme preference modules`);
      }
      if (/<img[\s>]/.test(codeOnly)) {
        if (IMG_ALLOWLIST.has(rel)) {
          seen.img.add(rel);
        } else {
          violations.push(
            `${rel}: raw <img> forbidden (use next/image; CAPTCHA data URIs only in allowlist)`,
          );
        }
      }
    }
  }
}

walkRepo(ROOT);
for (const dir of ["app", "components", "lib", "packages/design-system/src"]) {
  walkCode(path.join(ROOT, dir));
}

// Self-cleaning allowlist reminders so legacy lists only shrink.
const checkStale = (label, expected, actual) => {
  for (const rel of expected) {
    if (!actual.has(rel)) {
      warnings.push(
        `[allowlist-cleanup] ${rel} no longer needs ${label} — remove it from tools/arch_check.mjs`,
      );
    }
  }
};
checkStale("LEGACY_CSS_MODULES_MAX_LINES", LEGACY_CSS_MODULES_MAX_LINES.keys(), seen.cssModules);
checkStale("LEGACY_MAX_LINES_ALLOWLIST", LEGACY_MAX_LINES_ALLOWLIST.keys(), seen.maxLines);
checkStale("LEGACY_HEX_ALLOWLIST", LEGACY_HEX_ALLOWLIST, seen.hex);
checkStale("LEGACY_RGB_HSL_ALLOWLIST", LEGACY_RGB_HSL_ALLOWLIST, seen.rgbHsl);
checkStale("LEGACY_RADIX_ALLOWLIST", LEGACY_RADIX_ALLOWLIST, seen.radix);
checkStale("LEGACY_SELECT_ALLOWLIST", LEGACY_SELECT_ALLOWLIST, seen.select);
checkStale("LEGACY_COLLAPSE_ALLOWLIST", LEGACY_COLLAPSE_ALLOWLIST, seen.collapse);
checkStale("IMG_ALLOWLIST", IMG_ALLOWLIST, seen.img);

for (const w of warnings) console.warn(`[arch:warn] ${w}`);
if (violations.length > 0) {
  console.error("[arch:check] FAILED:");
  for (const v of violations) console.error(`  - ${v}`);
  process.exit(1);
}
console.log(`arch:check passed (${warnings.length} soft warnings)`);
