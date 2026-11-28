# Protected settings

```mermaid
%%{init: {"maxTextSize": 10}}%%
flowchart LR
  A[Longer than ten characters]
```

```mermaid
%%{init: {"maxEdges": 1}}%%
flowchart LR
  A --> B --> C --> D
```

```mermaid
%%{init: {"suppressErrorRendering": false}}%%
flowchart TD
  Broken -->
```

```mermaid
%%{init: {"securityLevel": "sandbox"}}%%
flowchart LR
  A[Sandboxed]
```

```mermaid
---
config:
  maxTextSize: 10
---
flowchart LR
  A[Longer than ten characters]
```

```mermaid
---
config:
  maxEdges: 1
---
flowchart LR
  A --> B --> C --> D
```

```mermaid
---
config:
  suppressErrorRendering: false
---
flowchart TD
  Broken -->
```

```mermaid
---
config:
  securityLevel: sandbox
---
flowchart LR
  A[Sandboxed]
```
