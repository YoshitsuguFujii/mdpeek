#!/usr/bin/env node
// Maintainer tool for the mermaid bundled in assets/. Requires Node and npm; mdpeek users do not need it.
//
//   node scripts/update-mermaid.mjs update <version>   replace assets/ with @mermaid-js/tiny@<version>
//   node scripts/update-mermaid.mjs audit [<version>]  npm audit assets/mermaid.bundled.txt (or the list an update to <version> would write)

import { execFile } from "node:child_process";
import { createHash } from "node:crypto";
import { realpathSync } from "node:fs";
import { mkdir, mkdtemp, readdir, readFile, rename, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

const run = promisify(execFile);

const ALLOWED_LICENSES = new Set(["MIT", "ISC", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0", "0BSD", "BlueOak-1.0.0"]);
const CHOSEN_LICENSES = new Map([["(MPL-2.0 OR Apache-2.0)", "Apache-2.0"]]);
// The tiny bundle has no source map. Packages of the full bundle are excluded only when their marker is absent from it.
const ABSENT_PACKAGE_MARKERS = new Map([["elkjs", "org.eclipse.elk"]]);
const WORKSPACE_PACKAGES = [{ name: "@mermaid-js/parser", dist: "../../parser/dist/" }];
const MIT_TEXT = "Permission is hereby granted, free of charge, to any person obtaining a copy";

export function verifyIntegrity(spec, tarball, integrity) {
  const [algorithm, expected] = integrity.split(/-(.*)/s);
  const actual = createHash(algorithm).update(tarball).digest("base64");
  if (actual !== expected) {
    throw new Error(`${spec}: tarball does not match the registry integrity ${integrity}`);
  }
}

// A package of the mermaid repository is bundled from its dist, so its own dependencies appear only in that content.
export function bundledPackages(sourceMap, manifest) {
  const { sources, sourcesContent = [] } = JSON.parse(sourceMap);
  const found = new Map();
  const add = (pkg) => found.set(`${pkg.name}@${pkg.version}`, pkg);
  sources.forEach((source, i) => {
    if (source.includes("node_modules/")) {
      const [pkg] = pnpmPackagesIn(source);
      if (!pkg) {
        throw new Error(`source map: ${source} is not a pnpm package path; update the extraction before trusting the package list`);
      }
      add(pkg);
      return;
    }
    if (source.startsWith("../src/")) return;
    const workspace = WORKSPACE_PACKAGES.find(({ dist }) => source.startsWith(dist));
    if (!workspace) {
      throw new Error(`source map: ${source} is neither mermaid's own source nor a known package of its repository; update the extraction before trusting the package list`);
    }
    if (typeof sourcesContent[i] !== "string") {
      throw new Error(`source map: ${source} has no content, so the packages bundled in ${workspace.name} are unknown`);
    }
    add({ name: workspace.name, version: dependencyVersion(manifest, workspace.name) });
    pnpmPackagesIn(sourcesContent[i]).forEach(add);
  });
  if (found.size === 0) {
    throw new Error("source map: no bundled package found; the license, audit and notice checks would cover nothing");
  }
  return [...found.values()].sort((a, b) => compare(a.name, b.name) || compare(a.version, b.version));
}

export function excludeAbsentPackages(packages, bundle, markers = ABSENT_PACKAGE_MARKERS) {
  const kept = [];
  const excluded = [];
  for (const pkg of packages) {
    const marker = markers.get(pkg.name);
    if (marker && !bundle.includes(marker)) {
      excluded.push({ ...pkg, marker });
    } else {
      kept.push(pkg);
    }
  }
  return { kept, excluded };
}

export function chooseLicense(id, declared, text) {
  const license = declared || (text.replace(/\s+/g, " ").includes(MIT_TEXT) ? "MIT" : "");
  if (!license) {
    throw new Error(`${id}: no license field, and its license text is not recognized`);
  }
  const chosen = CHOSEN_LICENSES.get(license) ?? license;
  if (!ALLOWED_LICENSES.has(chosen)) {
    throw new Error(`${id}: license ${license} is not in the allowlist`);
  }
  return chosen;
}

export function licenseSection(readme) {
  const lines = readme.split("\n");
  const start = lines.findIndex((line) => /^#+\s+licen[cs]e\b/i.test(line));
  if (start < 0) return null;
  const level = lines[start].match(/^#+/)[0].length;
  const end = lines.findIndex((line, i) => i > start && /^#+\s/.test(line) && line.match(/^#+/)[0].length <= level);
  return lines.slice(start, end < 0 ? undefined : end).join("\n").trim();
}

// Catches a package the list misses only when the bundle keeps its path, so it does not replace reading the source map.
function checkPackagePathsListed(bundle, packages) {
  const listed = new Set(packages.map((pkg) => `${pkg.name}@${pkg.version}`));
  const missing = [...new Set(pnpmPackagesIn(bundle).map((pkg) => `${pkg.name}@${pkg.version}`))].filter((id) => !listed.has(id));
  if (missing.length > 0) {
    throw new Error(`the bundle contains the path of ${missing.join(", ")}, which the package list lacks`);
  }
}

// Checks the script exactly as mermaid.go embeds it, so a sequence split between the notice and the bundle is caught too.
export function checkEmbeddedLibrary(notice, bundle) {
  const comment = "/*!\n" + notice + "*/";
  const library = comment + "\n" + bundle;
  if (/<\/script/i.test(library)) {
    throw new Error("mermaid library: contains </script, which would end the inline script");
  }
  const commentOpen = library.indexOf("<!--");
  if (commentOpen >= 0 && /<script/i.test(library.slice(commentOpen))) {
    throw new Error("mermaid library: contains <!-- followed by <script, which would break the inline script");
  }
  if (library.indexOf("*/") !== comment.length - 2) {
    throw new Error("mermaid library: the notice contains */, which would end the license comment");
  }
  // The CSP hash is taken over these bytes, but the browser turns CR into LF and NUL into U+FFFD before it hashes the script.
  if (/[\r\0]/.test(library)) {
    throw new Error("mermaid library: contains a carriage return or NUL, which the browser would change, so the CSP hash would not match");
  }
}

export function auditFindings(report) {
  // npm audit reports a failure, such as an unreachable registry, as {message, error} with the same exit code as findings.
  if (report.error || !report.vulnerabilities || !report.metadata?.vulnerabilities) {
    throw new Error(`npm audit did not report on vulnerabilities: ${report.error?.summary ?? report.message ?? "no vulnerabilities in its report"}`);
  }
  return Object.values(report.vulnerabilities)
    .map((vulnerability) => ({
      name: vulnerability.name,
      severity: vulnerability.severity,
      advisories: vulnerability.via
        .filter((via) => typeof via === "object")
        .map(({ title, url, range }) => ({ title, url, range })),
    }))
    .filter((finding) => finding.advisories.length > 0);
}

export async function update(version, { assetsDir, registry = npmRegistry, today = new Date().toISOString().slice(0, 10) }) {
  requireFullVersion(version);
  const work = await mkdtemp(join(tmpdir(), "mdpeek-mermaid-"));
  try {
    const { tiny, full, bundle, packages, excluded } = await bundledListOf(registry, version, work);

    const installed = await installPackages(registry, packages, join(work, "packages"));
    const notices = [];
    for (const pkg of packages) {
      notices.push(await noticeOf(`${pkg.name}@${pkg.version}`, pkg.dir ?? join(installed, "node_modules", alias(pkg, packages))));
    }
    const notice = noticeText(notices);
    checkEmbeddedLibrary(notice, bundle);

    const findings = auditFindings(await registry.audit(installed));
    if (findings.length > 0) {
      throw new Error(`known vulnerabilities in the bundled packages:\n${formatFindings(findings)}`);
    }

    const record = [
      `version: ${version}`,
      `source: npm @mermaid-js/tiny@${version} dist/mermaid.tiny.js`,
      `integrity: ${tiny.integrity}`,
      `sha256: ${createHash("sha256").update(bundle).digest("hex")}`,
      `bundled: indirect, from the source map of npm mermaid@${version} (integrity ${full.integrity}) as an upper bound` +
        excluded.map((pkg) => `; excluded ${pkg.name}@${pkg.version} (no "${pkg.marker}" in the bundle)`).join(""),
      `checked: ${today}, npm audit found 0 vulnerabilities in ${packages.length} packages`,
    ];
    await writeAssets(assetsDir, {
      "mermaid.min.js": bundle,
      "mermaid.LICENSE": await readFile(join(tiny.dir, "LICENSE"), "utf8"),
      "mermaid.NOTICE.txt": notice,
      "mermaid.bundled.txt": packages.map((pkg) => `${pkg.name}@${pkg.version}\n`).join(""),
      MERMAID_VERSION: record.join("\n") + "\n",
    });
  } finally {
    await rm(work, { recursive: true, force: true });
  }
}

export async function audit(version, { assetsDir, registry = npmRegistry }) {
  const work = await mkdtemp(join(tmpdir(), "mdpeek-audit-"));
  try {
    let packages;
    if (version) {
      requireFullVersion(version);
      ({ packages } = await bundledListOf(registry, version, work));
    } else {
      packages = listedPackages(await readFile(join(assetsDir, "mermaid.bundled.txt"), "utf8"));
    }
    const dir = join(work, "packages");
    await writeManifest(packages, dir);
    await registry.lock(dir);
    return { packages, findings: auditFindings(await registry.audit(dir)) };
  } finally {
    await rm(work, { recursive: true, force: true });
  }
}

const LISTED_PACKAGE = /^((?:@[^\s/@]+\/)?[^\s/@]+)@(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)$/;

function listedPackages(list) {
  const packages = list
    .split("\n")
    .filter(Boolean)
    .map((line) => {
      const match = line.match(LISTED_PACKAGE);
      if (!match) {
        throw new Error(`assets/mermaid.bundled.txt has the line ${JSON.stringify(line)}, which is not name@version`);
      }
      return { name: match[1], version: match[2] };
    });
  if (packages.length === 0) {
    throw new Error("assets/mermaid.bundled.txt lists no package; the audit would cover nothing");
  }
  return packages;
}

function requireFullVersion(version) {
  if (!/^\d+\.\d+\.\d+$/.test(version)) {
    throw new Error(`${version} is not a full version such as 12.3.0`);
  }
}

const PNPM_PACKAGE_PATH = /node_modules\/\.pnpm\/([^/"\s]+)\/node_modules\/((?:@[^/"\s]+\/)?[^/"\s]+)\//g;

function pnpmPackagesIn(text) {
  return [...text.matchAll(PNPM_PACKAGE_PATH)].map(([path, dir, name]) => {
    const prefix = `${name.replace("/", "+")}@`;
    if (!dir.startsWith(prefix)) {
      throw new Error(`${path}: the pnpm directory ${dir} does not start with ${prefix}; update the extraction before trusting the package list`);
    }
    const version = dir.slice(prefix.length).split("_")[0];
    if (!version) {
      throw new Error(`${path}: the pnpm directory ${dir} has no version after ${prefix}; update the extraction before trusting the package list`);
    }
    return { name, version };
  });
}

// pnpm publishes a workspace:^ dependency as ^ and the version of the workspace package it was built with.
function dependencyVersion(manifest, name) {
  const match = (manifest.dependencies?.[name] ?? "").match(/^[\^~]?(\d+\.\d+\.\d+)$/);
  if (!match) {
    throw new Error(`mermaid depends on ${name} as "${manifest.dependencies?.[name] ?? ""}", not at a version, so the bundled ${name} is unknown`);
  }
  return match[1];
}

const npmRegistry = {
  async integrity(spec) {
    return JSON.parse((await run("npm", ["view", spec, "dist.integrity", "--json"])).stdout);
  },
  async pack(spec, dir) {
    const [packed] = JSON.parse((await run("npm", ["pack", spec, "--json", "--pack-destination", dir])).stdout);
    return join(dir, packed.filename);
  },
  async install(dir) {
    await run("npm", ["install", "--ignore-scripts", "--no-audit", "--no-fund"], { cwd: dir });
  },
  async lock(dir) {
    await run("npm", ["install", "--package-lock-only", "--ignore-scripts", "--no-audit", "--no-fund"], { cwd: dir });
  },
  async audit(dir) {
    try {
      return JSON.parse((await run("npm", ["audit", "--json"], { cwd: dir, maxBuffer: 64 << 20 })).stdout);
    } catch (error) {
      // npm audit exits non-zero when it finds vulnerabilities; the report is still on stdout.
      if (error.stdout) return JSON.parse(error.stdout);
      throw error;
    }
  },
};

async function fetchPackage(registry, spec, work) {
  const integrity = await registry.integrity(spec);
  const dir = await mkdtemp(join(work, "package-"));
  const tarball = await registry.pack(spec, dir);
  verifyIntegrity(spec, await readFile(tarball), integrity);
  await run("tar", ["-xzf", tarball, "-C", dir]);
  return { integrity, dir: join(dir, "package") };
}

// The list starts with the bundle itself and mermaid, which it is built from, since advisories name either one; update and audit both cover this list.
async function bundledListOf(registry, version, work) {
  const tiny = await fetchPackage(registry, `@mermaid-js/tiny@${version}`, work);
  const full = await fetchPackage(registry, `mermaid@${version}`, work);
  const bundle = await readFile(join(tiny.dir, "dist/mermaid.tiny.js"), "utf8");
  const { kept, excluded } = excludeAbsentPackages(await bundledPackagesOf(full.dir), bundle);
  checkPackagePathsListed(bundle, kept);
  const packages = [{ name: "@mermaid-js/tiny", version, dir: tiny.dir }, { name: "mermaid", version, dir: full.dir }, ...kept];
  return { tiny, full, bundle, packages, excluded };
}

async function bundledPackagesOf(mermaidDir) {
  const sourceMap = await readFile(join(mermaidDir, "dist/mermaid.min.js.map"), "utf8");
  return bundledPackages(sourceMap, JSON.parse(await readFile(join(mermaidDir, "package.json"), "utf8")));
}

// Different versions of one package are installed side by side under aliases.
function alias(pkg, packages) {
  const versions = packages.filter((other) => other.name === pkg.name).length;
  return versions > 1 ? `${pkg.name}__${pkg.version.replace(/\W/g, "_")}` : pkg.name;
}

async function writeManifest(packages, dir) {
  const dependencies = Object.fromEntries(packages.map((pkg) => [alias(pkg, packages), `npm:${pkg.name}@${pkg.version}`]));
  await mkdir(dir, { recursive: true });
  await writeFile(join(dir, "package.json"), JSON.stringify({ name: "mdpeek-bundled-mermaid", private: true, dependencies }, null, 2));
}

async function installPackages(registry, packages, dir) {
  await writeManifest(packages, dir);
  await registry.install(dir);
  return dir;
}

async function noticeOf(id, dir) {
  const manifest = JSON.parse(await readFile(join(dir, "package.json"), "utf8"));
  const files = await readdir(dir);
  const licenseFile = files.find((file) => /^(licen[cs]e|copying)\b/i.test(file));
  let text;
  let origin;
  if (licenseFile) {
    text = await readFile(join(dir, licenseFile), "utf8");
    origin = licenseFile;
  } else {
    const readme = files.find((file) => /^readme\b/i.test(file));
    text = readme && licenseSection(await readFile(join(dir, readme), "utf8"));
    origin = `the License section of ${readme}`;
    if (!text) {
      throw new Error(`${id}: no license file and no License section in a README; check it by hand`);
    }
  }
  const declared = typeof manifest.license === "object" ? manifest.license.type : (manifest.license ?? "");
  const license = chooseLicense(id, declared, text);
  return { id, license: license === declared || !declared ? license : `${license}, chosen from ${declared}`, origin, text: text.replace(/\r\n?/g, "\n").trim() };
}

function noticeText(notices) {
  const groups = new Map();
  for (const notice of notices) {
    groups.set(notice.text, [...(groups.get(notice.text) ?? []), notice]);
  }
  const sections = [...groups].map(([text, members]) =>
    [...members.map((notice) => `${notice.id} (${notice.license}; from ${notice.origin})`), "", text].join("\n"),
  );
  const header = "Third-party notices for the mermaid bundle (@mermaid-js/tiny) embedded in mdpeek previews.";
  return [header, ...sections].join("\n\n" + "-".repeat(72) + "\n\n") + "\n";
}

// MERMAID_VERSION is replaced last, so a replacement that fails part way keeps the old record, and the Go tests catch a bundle it does not match.
export async function writeAssets(assetsDir, files) {
  const names = Object.keys(files).sort((a, b) => (a === "MERMAID_VERSION") - (b === "MERMAID_VERSION"));
  const temporary = (name) => join(assetsDir, `.${name}.tmp`);
  await mkdir(assetsDir, { recursive: true });
  try {
    for (const name of names) {
      await writeFile(temporary(name), files[name]);
    }
    for (const name of names) {
      await rename(temporary(name), join(assetsDir, name));
    }
  } finally {
    await Promise.all(names.map((name) => rm(temporary(name), { force: true })));
  }
}

function formatFindings(findings) {
  return findings
    .map((finding) =>
      [`${finding.name} (${finding.severity})`, ...finding.advisories.map((a) => `  affected ${a.range}: ${a.title} ${a.url}`)].join("\n"),
    )
    .join("\n");
}

function compare(a, b) {
  return a < b ? -1 : a > b ? 1 : 0;
}

export async function main([command, version], { assetsDir = join(dirname(fileURLToPath(import.meta.url)), "..", "assets"), registry = npmRegistry } = {}) {
  try {
    if (command === "update" && version) {
      await update(version, { assetsDir, registry });
      console.log(`assets/ now bundles @mermaid-js/tiny@${version}. Review the diff of mermaid.NOTICE.txt and the GitHub Advisory Database before committing.`);
      return 0;
    }
    if (command === "audit") {
      const { packages, findings } = await audit(version, { assetsDir, registry });
      if (findings.length > 0) {
        console.error(`npm audit found vulnerabilities in ${version ? `mermaid@${version}` : "the bundled packages"}:\n${formatFindings(findings)}`);
        return 1;
      }
      console.log(`npm audit found 0 vulnerabilities in ${packages.length} packages.`);
      return 0;
    }
    console.error("usage: node scripts/update-mermaid.mjs update <version> | audit [<version>]");
    return 2;
  } catch (error) {
    console.error(`update-mermaid: ${error.message}`);
    return 1;
  }
}

// Node resolves symlinks in import.meta.url but not in argv[1], so both are compared as real paths.
if (process.argv[1] && realpathSync(process.argv[1]) === realpathSync(fileURLToPath(import.meta.url))) {
  process.exitCode = await main(process.argv.slice(2));
}
