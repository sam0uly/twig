// CUE deployment schema
package deploy

#Service: {
	name:     string
	replicas: int & >=1 | *2
	enabled:  bool | *true
	image:    "registry.local/\(name):latest"
	meta:     null | {...}
}
