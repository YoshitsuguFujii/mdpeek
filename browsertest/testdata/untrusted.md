# Diagrams from untrusted sources

Text before the diagrams.

```mermaid
flowchart LR
  A["<img src=missing.png onerror=window.__pwned=true>"]
```

```mermaid
flowchart LR
  A["<script>window.__pwned=true</script>"]
```

```mermaid
flowchart LR
  A["<a href='javascript:window.__pwned=true'>link</a>"]
```

```mermaid
flowchart LR
  A[Link]
  B[Call]
  click A "javascript:window.__pwned=true"
  click B call pwn()
```

```mermaid
%%{init: {"securityLevel": "loose"}}%%
flowchart LR
  A["<img src=missing.png onerror=window.__pwned=true>"]
  click A call pwn()
```

```mermaid
%%{init: {"themeCSS": "body, header, h1, p, .back-to-top { color: red !important; display: none !important; }"}}%%
flowchart LR
  A[Theme CSS]
```

```mermaid
%%{init: {"dompurifyConfig": {"ADD_ATTR": ["onerror"]}}}%%
flowchart LR
  A["<img src=missing.png onerror=window.__pwned=true>"]
```

```mermaid
flowchart LR
  A[Class]:::evil
  classDef evil fill:red} body, header, h1, p { display: none } .x {color:red
```

```mermaid
---
config:
  securityLevel: loose
  themeCSS: "header, h1, p { display: none !important; }"
  dompurifyConfig:
    ADD_ATTR: [onerror]
---
flowchart LR
  A["<img src=missing.png onerror=window.__pwned=true>"]
  click A call pwn()
```

```mermaid
flowchart LR
  A[Class that parses]:::evil
  classDef evil fill:#f00,position:fixed,top:0,left:0,width:100vw,height:100vh,z-index:9999
```

```mermaid
%%{init: {"securityLevel": "antiscript"}}%%
flowchart LR
  A["<img src=missing.png onerror=window.__pwned=true>"]
```

```mermaid
flowchart LR
  A["<style>header, h1, p, .back-to-top { display: none !important; }</style>"]
```

```mermaid
flowchart LR
  A["<svg onload=window.__pwned=true></svg>"]
  B["<iframe srcdoc='<script>parent.__pwned=true</script>'></iframe>"]
```

```mermaid
flowchart LR
  A["<img src='http://192.0.2.1/evil.png'>"]
```

```mermaid
flowchart LR
  A[Fixed style]
  style A fill:red,position:fixed,top:0,left:0,width:100vw,height:100vh
```

```mermaid
flowchart LR
  A["<div style='position:fixed;top:0;left:0;width:100vw;height:100vh;background:red;z-index:9999'>cover</div>"]
```

```mermaid
flowchart LR
  A["</title><title>pwned</title><script>window.__pwned=true</script>"]
```

Text after the diagrams.
