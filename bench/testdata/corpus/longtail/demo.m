% Compute norm
function y = norm2(x)
  if length(x) == 0
    y = 0;
    return
  end
  y = sqrt(sum(x .^ 2));
end
