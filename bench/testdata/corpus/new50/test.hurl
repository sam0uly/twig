# API test
GET https://example.com/status
HTTP 200
[Asserts]
jsonpath "$.ok" == true
