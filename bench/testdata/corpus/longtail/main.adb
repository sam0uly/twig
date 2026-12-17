-- Ada procedure
with Ada.Text_IO;
procedure Main is
   Count : Integer := 42;
begin
   if Count > 0 then
      Ada.Text_IO.Put_Line ("ok");
   end if;
end Main;
