type Identity = <T>(x: T) => T;
// <- keyword
//   ^^^^^^^^ type
//              ^ operator
//               ^ !tag
type Alias<T> = React.ReactNode;
//                    ^^^^^^^^^ type
type Props = { n: React.ReactNode; a: [string?]; b: number };
//                      ^^^^^^^^^ type
//                                               ^ key
function pick<T extends { id: number }>(x: T) {
//       ^^^^ function
  const re =
  /* leading comment */

    /foo\/bar/gi;
//  ^^^^^^^^^^^^ string
  const s = `a ${`b \` } c`} ${ /* } */ x } d`;
//                  ^^ escape
//                              ^^^^^^^ comment
  const v = ok?!a:b;
//              ^ !key
  return (
    /* main view */
    <Table<
//   ^^^^^ tag
      UserRow
//    ^^^^^^^ type
    > data={rows} />
//    ^^^^ key
  );
}
export const items = list.map(x=><Item>Tom &amp; Jerry</Item>);
// <- keyword
//                                ^^^^ tag
//                                         ^^^^^ escape
//                                                      ^^^^ tag
