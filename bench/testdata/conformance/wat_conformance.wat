;; WebAssembly Text module
; ^^^^^^^^^^^^^^^^^^^^^^^^ Comment
(; outer (; inner ;) still ;)
; ^^^^^^^^^^^^^^^^^^^^^^^^^^^ Comment
(module
; ^^^^^ Keyword
  (func $add (param $a i32) (result i32)
;  ^^^^ Keyword
;       ^^^^ Constant
;             ^^^^^ Keyword
;                   ^^ Constant
;                      ^^^ Type
;                            ^^^^^^ Keyword
;                                   ^^^ Type
    (local.get $a)
;    ^^^^^ Keyword
;          ^^^ Keyword
;              ^^ Constant
    (i32.const 42)))
;    ^^^ Type
;        ^^^^^ Keyword
;              ^^ Number
