// Pascal / Delphi program
program Hello;
{ brace block comment }
(* alt block comment *)
var
  Count: Integer;
  Ready: Boolean;
  Msg: String;
begin
  Count := 42;
  Ready := True;
  Msg := 'It''s working!';
  if Ready and (Count > 0) then
    WriteLn(Msg)
  else
    Count := 0;
end.
