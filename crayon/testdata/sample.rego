# OPA authorization policy
package authz

import rego.v1

default allow := false

allow if {
	some role in input.user.roles
	role == "admin"
	not input.suspended
}

raw_msg := `multi
line`
