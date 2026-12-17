/* outer /* inner */ still */
// ^^^^^^^^^^^^^^^^^^^^^^^^^^ Comment
@vertex
// ^^^^ Tag
fn vs_main(@location(0) pos: vec3f) -> vec4f {
// <- Keyword
// ^^^^^^^ Function
//         ^^^^^^^^^ Tag
//                   ^ Number
//                           ^^^^^ Type
//                                     ^^^^^ Type
    let ok: bool = true;
//  ^^^ Keyword
//          ^^^^ Type
//                 ^^^^ Boolean
    return vec4f(pos, 1.0f);
//  ^^^^^^ Keyword
//                    ^^^^ Number
}
