-- Luau conformance
-- ^^^^^^^^^^^^^^^^ Comment
--[[ block comment ]]
-- ^^^^^^^^^^^^^^^^^^ Comment
export type Point = { x: number, ok: boolean }
-- ^^^ Keyword
--     ^^^^ Keyword
--          ^^^^^ Type
--                       ^^^^^^ Type
--                                   ^^^^^^^ Type
local msg = `x={p.x}`
-- ^^ Keyword
--          ^^^ String
--             ^ Punct
--                 ^ Punct
return nil
-- ^^^ Keyword
--     ^^^ Constant
