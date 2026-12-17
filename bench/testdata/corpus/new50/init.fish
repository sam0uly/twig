# Fish helper
function greet --argument name
  if test -n "$name"
    echo "hello $name"
  else
    return 1
  end
end
