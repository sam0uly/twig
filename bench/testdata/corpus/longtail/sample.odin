package main

import "core:fmt"

/* nested /* inner */ comment */
@require_results
add :: proc(a, b: i32) -> (i32, bool) {
    raw := `multi
line`
    if a == 0 {
        return b, true
    }
    return a + b, false
}
