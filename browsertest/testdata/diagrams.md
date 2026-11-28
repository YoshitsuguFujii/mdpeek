# Diagrams

```mermaid
flowchart LR
  Start[Request arrives] --> Check{Valid?}
  Check -->|yes| Done[Response sent]
```

```mermaid
sequenceDiagram
  Alice->>Bob: Hello Bob
  Bob-->>Alice: Hi Alice
```

```mermaid
flowchart TD
  A[受付] --> B[承認待ち]
```

```mermaid
sequenceDiagram
  Alice->>Bob: 1 < 2 & 3 > 2 "double" 'single'
```

```mermaid
flowchart TD

    First[Indented first]

        First --> Second[Indented second]
```
