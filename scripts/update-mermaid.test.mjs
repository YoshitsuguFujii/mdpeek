import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdir, mkdtemp, readdir, readFile, symlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import {
  audit,
  auditFindings,
  bundledPackages,
  chooseLicense,
  checkEmbeddedLibrary,
  excludeAbsentPackages,
  licenseSection,
  main,
  update,
  verifyIntegrity,
  writeAssets,
} from "./update-mermaid.mjs";

const mermaidManifest = { dependencies: { dompurify: "^3.4.17", "@mermaid-js/parser": "^2.0.1" } };

const integrityOf = (data) => "sha512-" + createHash("sha512").update(data).digest("base64");

test("a tarball matching the registry integrity is accepted", () => {
  const tarball = Buffer.from("tarball");
  assert.doesNotThrow(() => verifyIntegrity("mermaid@12.3.0", tarball, integrityOf(tarball)));
});

test("a tarball differing from the registry integrity stops the update", () => {
  assert.throws(
    () => verifyIntegrity("mermaid@12.3.0", Buffer.from("tampered"), integrityOf(Buffer.from("tarball"))),
    /mermaid@12\.3\.0.*integrity/,
  );
});

test("bundled packages are read from the pnpm paths of the source map, one per name and version", () => {
  const sourceMap = JSON.stringify({
    sources: [
      "../src/mermaid.ts",
      "../../../node_modules/.pnpm/dompurify@3.4.17/node_modules/dompurify/dist/purify.es.mjs",
      "../../../node_modules/.pnpm/dompurify@3.4.17/node_modules/dompurify/dist/other.mjs",
      "../../../node_modules/.pnpm/@braintree+sanitize-url@7.1.2/node_modules/@braintree/sanitize-url/dist/index.js",
      "../../../node_modules/.pnpm/d3-path@1.0.9/node_modules/d3-path/src/path.js",
      "../../../node_modules/.pnpm/d3-path@3.1.0/node_modules/d3-path/src/path.js",
      "../../../node_modules/.pnpm/d3-transition@3.0.1_d3-selection@3.0.0/node_modules/d3-transition/src/index.js",
      "../../../node_modules/.pnpm/fastdom@1.0.12_patch_hash=10bad52c/node_modules/fastdom/fastdom.js",
    ],
  });

  assert.deepEqual(bundledPackages(sourceMap, mermaidManifest), [
    { name: "@braintree/sanitize-url", version: "7.1.2" },
    { name: "d3-path", version: "1.0.9" },
    { name: "d3-path", version: "3.1.0" },
    { name: "d3-transition", version: "3.0.1" },
    { name: "dompurify", version: "3.4.17" },
    { name: "fastdom", version: "1.0.12" },
  ]);
});

test("a source map that yields no bundled package, or a package path of another layout, stops the update", () => {
  assert.throws(() => bundledPackages(JSON.stringify({ sources: ["../src/mermaid.ts"] }), mermaidManifest), /no bundled package/);
  assert.throws(
    () => bundledPackages(JSON.stringify({ sources: ["../../../node_modules/dompurify/dist/purify.es.mjs"] }), mermaidManifest),
    /node_modules\/dompurify\/dist\/purify\.es\.mjs/,
  );
});

for (const dir of ["other@1.0.0", "d3", "dompurify", "dompurify+3.4.17"]) {
  test(`a pnpm path whose directory ${dir} does not start with the package name and an @ stops the update`, () => {
    const sourceMap = JSON.stringify({ sources: [`../../../node_modules/.pnpm/${dir}/node_modules/dompurify/dist/purify.es.mjs`] });

    assert.throws(() => bundledPackages(sourceMap, mermaidManifest), (error) => error.message.includes(`.pnpm/${dir}/node_modules/dompurify/`));
  });
}

for (const dir of ["dompurify@", "dompurify@_d3-selection@3.0.0"]) {
  test(`a pnpm path whose directory ${dir} has no version stops the update`, () => {
    const sourceMap = JSON.stringify({ sources: [`../../../node_modules/.pnpm/${dir}/node_modules/dompurify/dist/purify.es.mjs`] });

    assert.throws(() => bundledPackages(sourceMap, mermaidManifest), (error) => error.message.includes(`.pnpm/${dir}/node_modules/dompurify/`));
  });
}

// The parser of the mermaid repository is built into its dist with esbuild, which leaves the path of each package it bundles.
const parserChunk = [
  "// ../../node_modules/.pnpm/langium@4.4.0/node_modules/langium/lib/index.js",
  'var a = __commonJS({ "../../node_modules/.pnpm/vscode-jsonrpc@9.0.3/node_modules/vscode-jsonrpc/lib/common/is.js"(exports2) {} });',
  "// src/parse.ts",
].join("\n");

test("the packages bundled in the parser of the mermaid repository are read from its content, with the parser at the version mermaid depends on", () => {
  const sourceMap = JSON.stringify({
    sources: ["../src/mermaid.ts", "../../parser/dist/chunks/mermaid-parser.core/chunk-1.mjs"],
    sourcesContent: ["import x from './x';", parserChunk],
  });

  assert.deepEqual(bundledPackages(sourceMap, mermaidManifest), [
    { name: "@mermaid-js/parser", version: "2.0.1" },
    { name: "langium", version: "4.4.0" },
    { name: "vscode-jsonrpc", version: "9.0.3" },
  ]);
});

for (const source of ["../../other/dist/index.mjs", "webpack://LIB/src/index.ts", "../lib/index.js"]) {
  test(`a source map with ${source}, which is neither mermaid's own source nor a known package of its repository, stops the update`, () => {
    const sourceMap = JSON.stringify({ sources: ["../../../node_modules/.pnpm/dompurify@3.4.17/node_modules/dompurify/dist/purify.es.mjs", source], sourcesContent: ["", ""] });
    assert.throws(() => bundledPackages(sourceMap, mermaidManifest), (error) => error.message.includes(source));
  });
}

test("a source map without the content of the parser stops the update, since what the parser bundles is unknown", () => {
  const sourceMap = JSON.stringify({ sources: ["../../parser/dist/mermaid-parser.core.mjs"] });
  assert.throws(() => bundledPackages(sourceMap, mermaidManifest), /parser\/dist\/mermaid-parser\.core\.mjs.*content/);
});

for (const [name, dependencies] of [
  ["no dependency on the parser", {}],
  ["a dependency on the parser that is a range", { "@mermaid-js/parser": ">=2.0.1" }],
  ["a dependency on the parser that is a workspace reference", { "@mermaid-js/parser": "workspace:^" }],
]) {
  test(`a mermaid package with ${name} stops the update, since the bundled parser version is unknown`, () => {
    const sourceMap = JSON.stringify({ sources: ["../../parser/dist/mermaid-parser.core.mjs"], sourcesContent: [parserChunk] });
    assert.throws(() => bundledPackages(sourceMap, { dependencies }), /@mermaid-js\/parser/);
  });
}

test("a package is excluded only when its marker is confirmed absent from the bundle", () => {
  const packages = [
    { name: "dompurify", version: "3.4.17" },
    { name: "elkjs", version: "0.12.0" },
  ];
  const markers = new Map([["elkjs", "org.eclipse.elk"]]);

  assert.deepEqual(excludeAbsentPackages(packages, "var DOMPurify;", markers), {
    kept: [{ name: "dompurify", version: "3.4.17" }],
    excluded: [{ name: "elkjs", version: "0.12.0", marker: "org.eclipse.elk" }],
  });
  assert.deepEqual(excludeAbsentPackages(packages, 'var a="org.eclipse.elk.layered";', markers).kept, packages);
});

test("an allowed license is kept as declared", () => {
  assert.equal(chooseLicense("d3-path@3.1.0", "ISC", "ISC License"), "ISC");
});

test("a dual license that offers an allowed choice is recorded as that choice", () => {
  assert.equal(chooseLicense("dompurify@3.4.17", "(MPL-2.0 OR Apache-2.0)", "..."), "Apache-2.0");
});

test("a package without a license field is judged by its license text", () => {
  const mit = "Permission is hereby granted, free of charge, to any person obtaining a copy";
  assert.equal(chooseLicense("khroma@2.1.0", "", mit), "MIT");
  assert.equal(chooseLicense("khroma@2.1.0", "", "Permission is hereby granted, free of charge, to any person obtaining a\ncopy of this software"), "MIT");
  assert.throws(() => chooseLicense("unknown@1.0.0", "", "All rights reserved."), /unknown@1\.0\.0/);
});

test("a license outside the allowlist stops the update", () => {
  assert.throws(() => chooseLicense("elkjs@0.12.0", "EPL-2.0 OR GPL-3.0-or-later", "..."), /elkjs@0\.12\.0.*EPL-2\.0/);
});

test("the license section of a README runs from its heading to the next heading of the same level", () => {
  const readme = "# fastdom\n\n## Usage\n\nuse it\n\n## License\n\n(The MIT License)\n\nCopyright (c) 2016 Wilson Page\n\n### Terms\n\nterms\n\n## Contributors\n\nnames\n";
  assert.equal(licenseSection(readme), "## License\n\n(The MIT License)\n\nCopyright (c) 2016 Wilson Page\n\n### Terms\n\nterms");
  assert.equal(licenseSection("# no license here\n"), null);
});

test("a library whose license comment and bundle cannot end the inline script early is accepted", () => {
  assert.doesNotThrow(() => checkEmbeddedLibrary("Copyright (c) 2016", 'a="<!-- x -->";b="<scrip"+"t>";/* c */'));
});

for (const [name, notice, bundle] of [
  ["</script in the bundle", "notice", 'a="</SCRIPT>"'],
  ["<!-- followed by <script in the bundle", "notice", 'a="<!--";b="<script>"'],
  ["<!-- in the notice followed by <script in the bundle", "see <!--", 'b="<script>"'],
  ["*/ in the notice", "see /* and */ here", "a=1"],
  ["a carriage return in the notice", "line 1\r\nline 2", "a=1"],
  ["a carriage return in the bundle", "notice", "a=1;\rb=2"],
  ["a NUL in the bundle", "notice", "a=1;\0"],
]) {
  test(`a library with ${name} is rejected`, () => {
    assert.throws(() => checkEmbeddedLibrary(notice, bundle), /mermaid library/);
  });
}

test("audit findings name each vulnerable package with its severity and affected range", () => {
  const report = {
    vulnerabilities: {
      "js-yaml": {
        name: "js-yaml",
        severity: "high",
        via: [{ title: "Denial of service", url: "https://github.com/advisories/GHSA-x", severity: "high", range: "<4.3.2" }],
      },
      parent: { name: "parent", severity: "high", via: ["js-yaml"] },
    },
    metadata: { vulnerabilities: { high: 2, total: 2 } },
  };

  assert.deepEqual(auditFindings(report), [
    { name: "js-yaml", severity: "high", advisories: [{ title: "Denial of service", url: "https://github.com/advisories/GHSA-x", range: "<4.3.2" }] },
  ]);
  assert.deepEqual(auditFindings({ vulnerabilities: {}, metadata: { vulnerabilities: { total: 0 } } }), []);
});

// What npm 11 prints on stdout, with exit code 1, when it cannot reach the registry.
const unreachableRegistryReport = {
  message: "request to https://registry.npmjs.org/-/npm/v1/security/advisories/bulk failed",
  error: { code: "ENOTFOUND", summary: "request to https://registry.npmjs.org/-/npm/v1/security/advisories/bulk failed", detail: "" },
};

test("an audit report that is not a vulnerability report is an error, not 0 vulnerabilities", () => {
  assert.throws(() => auditFindings(unreachableRegistryReport), /npm audit.*registry\.npmjs\.org/);
  assert.throws(() => auditFindings({ vulnerabilities: {} }), /npm audit/);
});

test("an update that fails a check leaves the assets directory unchanged", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
  await writeFile(join(assets, "MERMAID_VERSION"), "version: 1.0.0\n");
  const registry = {
    integrity: async () => integrityOf(Buffer.from("published")),
    pack: async (spec, dir) => {
      const tarball = join(dir, "package.tgz");
      await writeFile(tarball, "tampered");
      return tarball;
    },
  };

  await assert.rejects(update("12.3.0", { assetsDir: assets, registry }), /integrity/);
  assert.deepEqual(await readdir(assets), ["MERMAID_VERSION"]);
  assert.equal(await readFile(join(assets, "MERMAID_VERSION"), "utf8"), "version: 1.0.0\n");
});

test("a write that fails part way leaves no temporary file and the old record", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
  await writeFile(join(assets, "MERMAID_VERSION"), "version: 1.0.0\n");

  await assert.rejects(writeAssets(assets, { MERMAID_VERSION: "version: 12.3.0\n", "mermaid.LICENSE": 42 }));
  assert.deepEqual(await readdir(assets), ["MERMAID_VERSION"]);
  assert.equal(await readFile(join(assets, "MERMAID_VERSION"), "utf8"), "version: 1.0.0\n");
});

test("a replacement that fails part way leaves no temporary file and the old record, which is replaced last", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
  await writeFile(join(assets, "MERMAID_VERSION"), "version: 1.0.0\n");
  await mkdir(join(assets, "mermaid.min.js", "blocker"), { recursive: true });

  await assert.rejects(writeAssets(assets, { MERMAID_VERSION: "version: 12.3.0\n", "mermaid.min.js": "bundle" }));
  assert.deepEqual((await readdir(assets)).sort(), ["MERMAID_VERSION", "mermaid.min.js"]);
  assert.equal(await readFile(join(assets, "MERMAID_VERSION"), "utf8"), "version: 1.0.0\n");
});

for (const version of ["12", "12.3", "latest", "12.3.0 --registry=x", "^12.3.0"]) {
  test(`an update to "${version}", which is not a full version, leaves the assets directory unchanged`, async () => {
    const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
    await writeFile(join(assets, "MERMAID_VERSION"), "version: 1.0.0\n");

    await assert.rejects(update(version, { assetsDir: assets, registry: await fakeRegistry() }), /full version/);
    assert.deepEqual(await readdir(assets), ["MERMAID_VERSION"]);
  });
}

test("an audit of a version that is not a full version is rejected", async () => {
  await assert.rejects(audit("latest", { assetsDir: tmpdir(), registry: await fakeRegistry() }), /full version/);
});

const packagesOf = async (dir) =>
  Object.values(JSON.parse(await readFile(join(dir, "package.json"), "utf8")).dependencies).map((spec) => spec.replace(/^npm:/, ""));

const listedIn = (list) => list.split("\n").filter(Boolean);

// A registry that serves hand-made tarballs, so update runs every step without the network.
// Its audit reports a vulnerability only for a package the audited manifest depends on, and keeps what that manifest lists.
async function fakeRegistry({ license = "MIT", licenseText = "DOMPurify license text", vulnerabilities = {}, auditReport, bundle = 'var DOMPurify="dompurify";' } = {}) {
  const root = await mkdtemp(join(tmpdir(), "mdpeek-registry-"));
  const tarballs = new Map();
  const publish = async (spec, files) => {
    const dir = join(root, spec.replace(/\W/g, "_"));
    for (const [path, content] of Object.entries(files)) {
      await mkdir(join(dir, "package", path, ".."), { recursive: true });
      await writeFile(join(dir, "package", path), content);
    }
    execFileSync("tar", ["-czf", join(dir, "package.tgz"), "-C", dir, "package"]);
    tarballs.set(spec, await readFile(join(dir, "package.tgz")));
  };
  await publish("@mermaid-js/tiny@12.3.0", {
    "package.json": JSON.stringify({ name: "@mermaid-js/tiny", license: "MIT" }),
    LICENSE: "The MIT License (MIT)\n\nCopyright (c) mermaid",
    "dist/mermaid.tiny.js": bundle,
  });
  await publish("mermaid@12.3.0", {
    "package.json": JSON.stringify({ name: "mermaid", license: "MIT" }),
    LICENSE: "The MIT License (MIT)\n\nCopyright (c) mermaid",
    "dist/mermaid.min.js.map": JSON.stringify({
      sources: [
        "../../../node_modules/.pnpm/dompurify@3.4.17/node_modules/dompurify/dist/purify.es.mjs",
        "../../../node_modules/.pnpm/elkjs@0.12.0/node_modules/elkjs/lib/elk.bundled.js",
      ],
    }),
  });
  const registry = {
    audited: null,
    integrity: async (spec) => integrityOf(tarballs.get(spec)),
    pack: async (spec, dir) => {
      await writeFile(join(dir, "package.tgz"), tarballs.get(spec));
      return join(dir, "package.tgz");
    },
    install: async (dir) => {
      await mkdir(join(dir, "node_modules/dompurify"), { recursive: true });
      await writeFile(join(dir, "node_modules/dompurify/package.json"), JSON.stringify({ name: "dompurify", license }));
      await writeFile(join(dir, "node_modules/dompurify/LICENSE"), licenseText);
    },
    lock: async () => {},
    audit: async (dir) => {
      registry.audited = await packagesOf(dir);
      const names = new Set(registry.audited.map((id) => id.slice(0, id.lastIndexOf("@"))));
      const found = Object.fromEntries(Object.entries(vulnerabilities).filter(([name]) => names.has(name)));
      return auditReport ?? { vulnerabilities: found, metadata: { vulnerabilities: { total: Object.keys(found).length } } };
    },
  };
  return registry;
}

const advisoryFor = (name) => ({ [name]: { name, severity: "high", via: [{ title: "XSS", url: "https://github.com/advisories/GHSA-z", range: "<12.3.1" }] } });

test("an update that passes every check writes the bundle, its records and its notice", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));

  const bundle = 'var DOMPurify=$r({"../../node_modules/.pnpm/dompurify@3.4.17/node_modules/dompurify/dist/purify.es.mjs"(e){}});';

  await update("12.3.0", { assetsDir: assets, registry: await fakeRegistry({ bundle }), today: "2026-11-28" });

  assert.deepEqual((await readdir(assets)).sort(), ["MERMAID_VERSION", "mermaid.LICENSE", "mermaid.NOTICE.txt", "mermaid.bundled.txt", "mermaid.min.js"]);
  assert.equal(await readFile(join(assets, "mermaid.min.js"), "utf8"), bundle);
  assert.equal(await readFile(join(assets, "mermaid.bundled.txt"), "utf8"), "@mermaid-js/tiny@12.3.0\nmermaid@12.3.0\ndompurify@3.4.17\n");
  const notice = await readFile(join(assets, "mermaid.NOTICE.txt"), "utf8");
  assert.match(notice, /@mermaid-js\/tiny@12\.3\.0 \(MIT; from LICENSE\)\nmermaid@12\.3\.0 \(MIT; from LICENSE\)\n\nThe MIT License \(MIT\)\n\nCopyright \(c\) mermaid/);
  assert.match(notice, /dompurify@3\.4\.17 \(MIT; from LICENSE\)\n\nDOMPurify license text/);
  assert.match(await readFile(join(assets, "MERMAID_VERSION"), "utf8"), /^version: 12\.3\.0$/m);
  assert.match(await readFile(join(assets, "MERMAID_VERSION"), "utf8"), /^checked: 2026-11-28, npm audit found 0 vulnerabilities in 3 packages$/m);
});

test("an update audits exactly the packages it writes to the bundled list, the mermaid bundle itself included", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
  const registry = await fakeRegistry();

  await update("12.3.0", { assetsDir: assets, registry, today: "2026-11-28" });

  const listed = listedIn(await readFile(join(assets, "mermaid.bundled.txt"), "utf8"));
  assert.deepEqual(registry.audited.sort(), [...listed].sort());
  assert.ok(listed.includes("mermaid@12.3.0") && listed.includes("@mermaid-js/tiny@12.3.0"));
});

test("an audit audits exactly the packages of the bundled list", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
  await writeFile(join(assets, "mermaid.bundled.txt"), "@mermaid-js/tiny@12.3.0\ndompurify@3.4.17\nmermaid@12.3.0\n");
  const registry = await fakeRegistry();

  await audit(undefined, { assetsDir: assets, registry });

  assert.deepEqual(registry.audited.sort(), ["@mermaid-js/tiny@12.3.0", "dompurify@3.4.17", "mermaid@12.3.0"]);
});

for (const [name, list] of [
  ["an empty bundled list", ""],
  ["a bundled list of blank lines", "\n\n"],
]) {
  test(`an audit of ${name} is rejected, not 0 vulnerabilities`, async () => {
    const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
    await writeFile(join(assets, "mermaid.bundled.txt"), list);

    await assert.rejects(audit(undefined, { assetsDir: assets, registry: await fakeRegistry() }), /mermaid\.bundled\.txt.*no package/);
  });

  test(`the audit command exits with 1 on ${name}`, async () => {
    const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
    await writeFile(join(assets, "mermaid.bundled.txt"), list);

    assert.equal(await main(["audit"], { assetsDir: assets, registry: await fakeRegistry() }), 1);
  });
}

for (const [name, line] of [
  ["a line without an @", "dompurify"],
  ["a line of a scoped name alone", "@braintree/sanitize-url"],
  ["a line of a name and an @ alone", "dompurify@"],
  ["a line of an @ and a version alone", "@3.4.17"],
  ["a line ending with a CR", "dompurify@3.4.17\r"],
  ["a line of a CR alone", "\r"],
  ["a line of spaces alone", "   "],
  ["a line with a space in the version", "dompurify@3.4.17 "],
  ["a line with a / outside the scope", "d3/path@1.0.9"],
  ["a line with a second @", "dompurify@3.4.17@1"],
  ["a line with a version range", "dompurify@^3.0.0"],
  ["a line with a dist-tag", "dompurify@latest"],
  ["a line with a version of two numbers", "dompurify@3.4"],
]) {
  const list = `mermaid@12.3.0\n${line}\n`;

  test(`an audit of a bundled list with ${name} is rejected and names the line`, async () => {
    const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
    await writeFile(join(assets, "mermaid.bundled.txt"), list);

    await assert.rejects(audit(undefined, { assetsDir: assets, registry: await fakeRegistry() }), (error) => error.message.includes(JSON.stringify(line)));
  });

  test(`the audit command exits with 1 on a bundled list with ${name}`, async () => {
    const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
    await writeFile(join(assets, "mermaid.bundled.txt"), list);

    assert.equal(await main(["audit"], { assetsDir: assets, registry: await fakeRegistry() }), 1);
  });
}

test("an audit of a bundled list of CRLF blank lines is rejected, not 2 packages", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
  await writeFile(join(assets, "mermaid.bundled.txt"), "\r\n\r\n");

  await assert.rejects(audit(undefined, { assetsDir: assets, registry: await fakeRegistry() }), (error) => error.message.includes(JSON.stringify("\r")));
});

test("an audit of a bundled list with a blank line between packages skips the blank line and audits every listed package", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
  await writeFile(join(assets, "mermaid.bundled.txt"), "@braintree/sanitize-url@7.1.2\n\nd3-path@1.0.9\n");
  const registry = await fakeRegistry();

  await audit(undefined, { assetsDir: assets, registry });

  assert.deepEqual(registry.audited.sort(), ["@braintree/sanitize-url@7.1.2", "d3-path@1.0.9"]);
});

test("an audit of a bundled list with pre-release and build versions audits those versions", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
  await writeFile(join(assets, "mermaid.bundled.txt"), "mermaid@12.3.0-rc.1\ndompurify@3.4.17+build.5\n");
  const registry = await fakeRegistry();

  await audit(undefined, { assetsDir: assets, registry });

  assert.deepEqual(registry.audited.sort(), ["dompurify@3.4.17+build.5", "mermaid@12.3.0-rc.1"]);
});

test("an audit of a version audits exactly the packages an update to that version lists", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
  await update("12.3.0", { assetsDir: assets, registry: await fakeRegistry(), today: "2026-11-28" });
  const registry = await fakeRegistry();

  await audit("12.3.0", { assetsDir: tmpdir(), registry });

  assert.deepEqual(registry.audited.sort(), listedIn(await readFile(join(assets, "mermaid.bundled.txt"), "utf8")).sort());
});

test("a license text with CRLF or CR line endings is written to the notice with LF line endings", async () => {
  const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
  const bundle = 'var DOMPurify=$r({"../../node_modules/.pnpm/dompurify@3.4.17/node_modules/dompurify/dist/purify.es.mjs"(e){}});';

  await update("12.3.0", { assetsDir: assets, registry: await fakeRegistry({ bundle, licenseText: "line 1\r\nline 2\rline 3\n" }), today: "2026-11-28" });

  const notice = await readFile(join(assets, "mermaid.NOTICE.txt"), "utf8");
  assert.doesNotMatch(notice, /\r/);
  assert.match(notice, /\(MIT; from LICENSE\)\n\nline 1\nline 2\nline 3\n/);
});

for (const [name, options, message] of [
  ["a license outside the allowlist", { license: "EPL-2.0" }, /dompurify@3\.4\.17.*EPL-2\.0/],
  [
    "a known vulnerability",
    { vulnerabilities: { dompurify: { name: "dompurify", severity: "moderate", via: [{ title: "XSS", url: "https://github.com/advisories/GHSA-y", range: "<3.4.17" }] } } },
    /vulnerabilities[\s\S]*dompurify \(moderate\)/,
  ],
  ["an audit report from an unreachable registry", { auditReport: unreachableRegistryReport }, /npm audit.*registry\.npmjs\.org/],
  ["a known vulnerability in mermaid itself", { vulnerabilities: advisoryFor("mermaid") }, /vulnerabilities[\s\S]*mermaid \(high\)/],
  ["a known vulnerability in @mermaid-js/tiny itself", { vulnerabilities: advisoryFor("@mermaid-js/tiny") }, /vulnerabilities[\s\S]*@mermaid-js\/tiny \(high\)/],
  [
    "a package path in the bundle that the package list lacks",
    { bundle: 'var a=$r({"../../node_modules/.pnpm/vscode-jsonrpc@9.0.3/node_modules/vscode-jsonrpc/lib/common/is.js"(e){}});' },
    /vscode-jsonrpc@9\.0\.3/,
  ],
]) {
  test(`an update that finds ${name} leaves the assets directory unchanged`, async () => {
    const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
    await writeFile(join(assets, "MERMAID_VERSION"), "version: 1.0.0\n");

    await assert.rejects(update("12.3.0", { assetsDir: assets, registry: await fakeRegistry(options) }), message);
    assert.deepEqual(await readdir(assets), ["MERMAID_VERSION"]);
    assert.equal(await readFile(join(assets, "MERMAID_VERSION"), "utf8"), "version: 1.0.0\n");
  });
}

test("the script run through a symlinked path runs its command", async () => {
  const dir = await mkdtemp(join(tmpdir(), "mdpeek-link-"));
  const link = join(dir, "update-mermaid.mjs");
  await symlink(fileURLToPath(new URL("./update-mermaid.mjs", import.meta.url)), link);

  const result = spawnSync(process.execPath, [link], { encoding: "utf8" });
  assert.equal(result.status, 2);
  assert.match(result.stderr, /usage: node scripts\/update-mermaid\.mjs/);
});

for (const [name, options, code] of [
  ["no vulnerabilities", {}, 0],
  ["a known vulnerability", { vulnerabilities: { dompurify: { name: "dompurify", severity: "moderate", via: [{ title: "XSS", url: "https://github.com/advisories/GHSA-y", range: "<3.4.17" }] } } }, 1],
  ["an audit report from an unreachable registry", { auditReport: unreachableRegistryReport }, 1],
]) {
  test(`the audit command exits with ${code} on ${name}`, async () => {
    const assets = await mkdtemp(join(tmpdir(), "mdpeek-assets-"));
    await writeFile(join(assets, "mermaid.bundled.txt"), "dompurify@3.4.17\n");

    assert.equal(await main(["audit"], { assetsDir: assets, registry: await fakeRegistry(options) }), code);
  });
}

for (const name of ["mermaid", "@mermaid-js/tiny"]) {
  test(`the audit command for a version exits with 1 on a known vulnerability in ${name} itself`, async () => {
    assert.equal(await main(["audit", "12.3.0"], { assetsDir: tmpdir(), registry: await fakeRegistry({ vulnerabilities: advisoryFor(name) }) }), 1);
  });
}
