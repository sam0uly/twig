% Family rules
parent(alice, bob).
grandparent(X, Z) :-
  parent(X, Y),
  parent(Y, Z).
