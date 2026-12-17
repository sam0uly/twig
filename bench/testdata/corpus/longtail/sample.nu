#!/usr/bin/env nu
# Nushell helper script
export def greet [name: string, --loud]: nothing -> string {
    let cfg = { prefix-text: "hi", enabled: true, extra: null }
    if $loud {
        return $"($cfg.prefix-text) ($name)"
    } else {
        return $name
    }
}
