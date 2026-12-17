;; WebAssembly Text Format module
(; nested (; inner ;) block comment ;)
(module
  (func $add (export "add") (param $a i32) (param $b i32) (result i32)
    (local.get $a)
    (local.get $b)
    (i32.add))
  (memory 1)
  (data (i32.const 0) "hello\n"))
