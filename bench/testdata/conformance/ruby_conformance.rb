items[0]<<"hello"
#       ^^ operator
#         ^^^^^^^ string
def check(user)
# <- keyword
#   ^^^^^ function
  @count = 1
  #^^^^^ constant
  puts user.Name if x==:ok
  #         ^^^^ plain
  #                    ^^^ constant
  re = /foo/i if str =~ /bar/
  #    ^^^^^^ string
  #                     ^^^^^ string
  sql = <<~SQL
    SELECT #{user}
    #      ^^ punct
  SQL
end
#^^ keyword
