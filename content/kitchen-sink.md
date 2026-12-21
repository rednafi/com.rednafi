---
title: Kitchen sink
date: 2024-01-01
lastmod: 2024-01-01
description: >-
    Visual regression fixture that renders every Markdown element the site styles. Not linked
    from anywhere.
hideRelated: true
robotsNoIndex: true
build:
    list: never
---

<!-- Visual regression fixture for tests/visual_test.go and tests/styles_test.go. Keep the
content stable: every edit changes the screenshot baselines. -->

A paragraph with **bold**, _italic_, `inline code`, a [local link](/archive/), an
[external link](https://example.com), a [`code link`](/tags/), <kbd>Ctrl</kbd> +
<kbd>K</kbd> and a footnote.[^1] The second sentence is long enough to wrap across the
reading column at every viewport.

## Second-level heading

Short paragraph under a second-level heading.

### Third-level heading

- An unordered list item
- Another item with `code`
    - A nested item

1. An ordered list item
2. Another ordered item

#### Fourth-level heading

> A plain blockquote that renders as a pull quote. It has enough words to wrap onto a second
> line.

> [!NOTE]
>
> A note alert with `inline code` and a [link](/about/).

> [!TIP]
>
> A tip alert.

> [!IMPORTANT]
>
> An important alert.

> [!WARNING]
>
> A warning alert.

> [!CAUTION]
>
> A caution alert with a list and code:
>
> - one
> - two
>
> ```sh
> rm -rf build
> ```

| Column | Type   | Notes                                    |
| ------ | ------ | ---------------------------------------- |
| id     | int    | Primary key                              |
| name   | string | A longer cell that pushes the table wide |

```go
package main

import "fmt"

func main() {
    fmt.Println("hello")
}
```

```go {hl_lines=["2"]}
func add(a, b int) int {
    return a + b
}
```

```diff
-old line
+new line
 unchanged line
```

```sh
echo "a shell block with a very long line that has to scroll horizontally inside the code block on phones"
```

##### Fifth-level heading

<details>
<summary>A collapsed section</summary>

Hidden content.

</details>

---

<!-- Raw HTML: the render-image hook gives local images no size. -->
<img src="/favicon.svg" alt="Site mark" width="64" height="64">

[^1]: The footnote text, with a backlink.
