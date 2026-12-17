#!/usr/bin/env bash
echo don\'t panic
#       ^^ escape
s=$'line 1
it\'s still inside
# ^^ escape
line 3'
if (( n > 0 )); then cat 0<<EOF; fi
# <- keyword
#                        ^ number
#                         ^^ operator
#                           ^^^ string
hello $USER
#     ^^^^^ constant
EOF
FOO=bar echo "${#arr[@]}" "${path##*/}"
#^^ key
#               ^ operator
#                ^^^ constant
#                                ^^ operator
