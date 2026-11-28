import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { mkdtemp, readdir, readFile, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

import {
  auditFindings,
  bundledPackages,
  chooseLicense,
  checkInlineScript,
  excludeAbsentPackages,
  licenseSection,
  update,
  verifyIntegrity,
} from "./update-mermaid.mjs";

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
      "../../parser/dist/chunks/index.mjs",
      "../../../node_modules/.pnpm/dompurify@3.4.17/node_modules/dompurify/dist/purify.es.mjs",
      "../../../node_modules/.pnpm/dompurify@3.4.17/node_modules/dompurify/dist/other.mjs",
      "../../../node_modules/.pnpm/@braintree+sanitize-url@7.1.2/node_modules/@braintree/sanitize-url/dist/index.js",
      "../../../node_modules/.pnpm/d3-path@1.0.9/node_modules/d3-path/src/path.js",
      "../../../node_modules/.pnpm/d3-path@3.1.0/node_modules/d3-path/src/path.js",
      "../../../node_modules/.pnpm/d3-transition@3.0.1_d3-selection@3.0.0/node_modules/d3-transition/src/index.js",
      "../../../node_modules/.pnpm/fastdom@1.0.12_patch_hash=10bad52c/node_modules/fastdom/fastdom.js",
    ],
  });

  assert.deepEqual(bundledPackages(sourceMap), [
    { name: "@braintree/sanitize-url", version: "7.1.2" },
    { name: "d3-path", version: "1.0.9" },
    { name: "d3-path", version: "3.1.0" },
    { name: "d3-transition", version: "3.0.1" },
    { name: "dompurify", version: "3.4.17" },
    { name: "fastdom", version: "1.0.12" },
  ]);
});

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

test("text that would end the inline script element early is rejected", () => {
  assert.doesNotThrow(() => checkInlineScript("bundle", 'a="<!-- x -->";b="<scrip"+"t>"'));
  assert.throws(() => checkInlineScript("bundle", 'a="</SCRIPT>"'), /bundle/);
  assert.throws(() => checkInlineScript("bundle", 'a="<!--";b="<script>"'), /bundle/);
});

test("text that would end the license comment early is rejected", () => {
  assert.doesNotThrow(() => checkInlineScript("notice", "Copyright (c) 2016", { comment: true }));
  assert.throws(() => checkInlineScript("notice", "see /* and */ here", { comment: true }), /notice/);
});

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
  };

  assert.deepEqual(auditFindings(report), [
    { name: "js-yaml", severity: "high", advisories: [{ title: "Denial of service", url: "https://github.com/advisories/GHSA-x", range: "<4.3.2" }] },
  ]);
  assert.deepEqual(auditFindings({ vulnerabilities: {} }), []);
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
