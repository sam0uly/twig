// Pascal conformance
// ^^^^^^^^^^^^^^^^^^ Comment
PROGRAM Demo;
// ^^^^ Keyword
//      ^^^^ Type
{ brace comment }
// ^^^^^^^^^^^^^^ Comment
(* alt comment *)
// ^^^^^^^^^^^^^^ Comment
VAR
// <- Keyword
  Msg: STRING;
//     ^^^^^^ Type
  Ok: BOOLEAN;
//    ^^^^^^^ Type
BEGIN
// ^^ Keyword
  Ok := TRUE;
//      ^^^^ Boolean
  Msg := 'It''s ok';
//       ^^^ String
//          ^^ Escape
//            ^^^^^ String
END.
// <- Keyword
