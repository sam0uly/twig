/** Apache Thrift user service IDL */
namespace go users

struct User {
  1: required i64 id,
  2: optional string email = "",
  3: bool active = true,
}

# RPC interface
service UserService {
  User getUser(1: i64 id) throws (1: NotFound err),
  oneway void ping(),
}
