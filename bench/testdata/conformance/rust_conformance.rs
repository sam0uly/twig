/// Documentation comment
// <- doc
#[serde::rename_all]
//^^^^^^^^^^^^^^^ tag
pub struct Point(i32);
//         ^^^^^ type
//         ^^^^^ !function
//               ^^^ type
pub fn spawn<'a, F: FnOnce() + Send>(f: F) {
//     ^^^^^ function
//           ^^ tag
    let r#type = r#"raw "str""#;
    //  ^^^^^^ plain
    //           ^^^^^^^^^^^^^^ string
    let ch = 'x';
    //       ^^^ string
    for i in 0..10 {
    //       ^ number
    //        ^^ punct
    //          ^^ number
        let p = pair.0.1;
        //          ^ punct
        //           ^ number
        println!("{p:?} {{ok}}", p = p);
        //^^^^^^ function
        //        ^^^^^ escape
        //              ^^ escape
    }
    /* outer /* nested */ still comment */
    //       ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^ comment
    let ok = true;
    //       ^^^^ boolean
}
