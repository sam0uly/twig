-- VHDL counter entity
library ieee;
use ieee.std_logic_1164.all;

entity Counter is
  port (
    clk   : in  std_logic;
    reset : in  std_logic := '0';
    done  : out boolean := false
  );
end entity Counter;

/* VHDL-2008 block comment */
architecture rtl of Counter is
  constant LABEL : string := "say ""hi""";
begin
  process(clk)
  begin
    if clk'event and clk = '1' then
      done <= true;
    end if;
  end process;
end architecture rtl;
