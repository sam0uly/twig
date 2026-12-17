<?=foo()?>
<!-- <- tag -->
<!-- ^ function -->
<?php // don't break ?><div>hi</div>
<!--                   ^ !comment -->
<!--                    ^^^ tag -->
<?php # it's fine ?><span>ok</span>
<!--                 ^^^^ tag -->
<?php
$msg = <<<SQL
    SQL query failed
//  ^^^^^^^^^^^^^^^^ string
    SELECT 1
//  ^^^^^^^^ string
SQL;
return "{$obj->prop}";
// <- keyword
//       ^^^^ constant
?>
<div>after</div>
<!--        ^^^ tag -->
