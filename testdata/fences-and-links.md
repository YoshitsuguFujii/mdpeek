# フェンスとリンク

## フェンスの書き方

```
言語名の無いフェンス <tag> & "quote"
```

~~~
チルダのフェンス
~~~

```go title="main.go"
fmt.Println("info string に続きがある")
```

    インデントのコードブロック
    <indented> & code

```mermaidx
graph TD; A-->B
```

```xmermaid
graph TD; A-->B
```

## リンク

- [外部のサイト](https://example.com/docs?lang=ja#intro)
- [メール](mailto:someone@example.com)
- [クエリ付きの相対パス](other.md?view=raw)
- [フラグメント付きの相対パス](other.md#section)
- [上のフォルダ](../shared/notes.md?a=1&b=2#top)
- [アンパサンドを含む外部の URL](https://example.com/search?q=a&amp;page=2)

## 画像

![データの画像](data:image/png;base64,iVBORw0KGgo=)

![クエリ付きの画像](images/diagram.png?v=2#frag)
