package main

import _ "embed"

var (
	//go:embed assets/mermaid.min.js
	mermaidBundle string
	//go:embed assets/mermaid.NOTICE.txt
	mermaidNotice string
)

var mermaidLibrary = "/*!\n" + mermaidNotice + "*/\n" + mermaidBundle

// Diagram sources and mermaid's messages are set with textContent; only SVG that mermaid produced under strict is set as HTML.
// mermaid removes the elements with the diagram id; its uppercase letter keeps it apart from goldmark's lowercase heading ids.
// The catch removes a diagram that is already inserted: a throw after prepend would otherwise leave the diagram next to the error.
const mermaidInitScript = `(async () => {
  const blocks = [...document.querySelectorAll(".mermaid-block")];
  const finish = () => { document.documentElement.dataset.mermaidDone = "1"; };
  const fail = (block, message) => {
    block.dataset.mermaidState = "error";
    const note = document.createElement("div");
    note.className = "mermaid-error";
    note.setAttribute("role", "alert");
    note.textContent = message;
    block.append(note);
  };
  if (typeof mermaid === "undefined") {
    blocks.forEach((block) => fail(block, "mermaid.js を読み込めませんでした"));
    finish();
    return;
  }
  const dark = window.matchMedia("(prefers-color-scheme: dark)").matches;
  document.documentElement.dataset.mermaidTheme = dark ? "dark" : "default";
  mermaid.initialize({ startOnLoad: false, securityLevel: "strict", suppressErrorRendering: true, theme: dark ? "dark" : "default" });
  let n = 0;
  for (const block of blocks) {
    const source = block.querySelector(".mermaid-source").textContent;
    try {
      const { svg } = await mermaid.render("mdpeekMermaid-" + n++, source);
      const diagram = document.createElement("div");
      diagram.className = "mermaid-diagram";
      diagram.innerHTML = svg;
      block.prepend(diagram);
      const element = diagram.querySelector("svg");
      if (element && element.viewBox.baseVal.width > diagram.clientWidth) {
        element.style.maxWidth = "none";
        element.style.width = element.viewBox.baseVal.width + "px";
      }
      block.dataset.mermaidState = "rendered";
    } catch (error) {
      block.querySelector(":scope > .mermaid-diagram")?.remove();
      fail(block, String((error && error.message) || error));
    }
  }
  finish();
})();`

const mermaidStylesheet = `.mermaid-block { margin: 1em 0; }
.mermaid-diagram { overflow-x: auto; text-align: center; }
.mermaid-block[data-mermaid-state=rendered] > .mermaid-source { display: none; }
.mermaid-error { margin-top: .5em; color: #c62828; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: .85rem; white-space: pre-wrap; }
@media (prefers-color-scheme: dark) { .mermaid-error { color: #ef9a9a; } }
`
