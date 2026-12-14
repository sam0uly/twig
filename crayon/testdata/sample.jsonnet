// Jsonnet template
local base = import 'base.libsonnet';
/* block comment */
local makeSvc(name, port=8080) = {
  apiVersion: 'v1',
  name: name,
  port: port,
  enabled: true,
  raw: @"verbatim ""quote""",
  extra: if port > 1024 then std.toString(port) else null,
};

makeSvc('api')
