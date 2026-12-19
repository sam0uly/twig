//// Module documentation for parser.
import gleam/int

/// Doubles a positive integer.
@deprecated("use scale instead")
pub fn double(n: Int) -> Result(Int, String) {
  case n > 0 {
    True -> Ok(n * 2)
    False -> Error("must be
positive")
  }
}
