= Typst Paper
// line comment
/* nested /* inner */ comment */
#let greet(name) = {
  if name == none {
    return auto
  }
  "Hello, " + name
}

#set text(size: 11pt, hyphenate: true)
Inline `code` and *bold* text.

```rust
fn main() { println!("hi"); }
```
