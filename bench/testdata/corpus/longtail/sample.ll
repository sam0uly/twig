; LLVM IR sample module
target triple = "x86_64-unknown-linux-gnu"

@.str = private unnamed_addr constant [6 x i8] c"hello\00"

define dso_local i32 @add(i32 nsw %a, i32 nsw %b) nounwind {
entry:
  %sum = add nsw i32 %a, %b
  %ok = icmp ne i32 %sum, 0
  br i1 %ok, label %yes, label %no
yes:
  ret i32 %sum
no:
  ret i32 0
}
