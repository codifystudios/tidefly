# Service templates

Templates are what the deploy wizard offers. Each is one YAML file,
`<category>/<slug>.yaml`, and its icon `<category>/<slug>.svg`, both built into
the plane: a new or changed template arrives with the next release.

The dashboard draws the icon in the colour of its text, so only the shape
counts: use one colour and no background. The file needs the `xmlns` of SVG.

```yaml
slug: my-app # the file name without .yaml
name: My App
description: Shown in the deploy wizard. Keep it short.
tags: [database, self-hosted]
versions: ["2.1", "2.0"] # quoted, so that 2.0 stays 2.0
default_version: "2.1"
docs_url: https://docs.example.com
official: false
fields:
  - key: service_name # always the first field
    label: Service Name
    type: string # string, port, credential, boolean or select
    placeholder: my-app
    required: true
    generated: false
  - key: password
    label: Password
    type: credential
    required: true
    generated: true # made up if the user gives none
    show_plaintext_once: true # shown after the deploy
  - key: log_level
    label: Log Level
    type: select
    default: info
    required: false
    generated: false
    options:
      - { value: info, label: Info }
      - { value: debug, label: Debug }
manifest:
  apiVersion: tidefly/v1
  kind: service
  metadata:
    name: "{service_name}"
  spec:
    container:
      image: example/my-app:{version}
      env:
        - { name: PASSWORD, value: "{password}" }
        - { name: LOG_LEVEL, value: "{log_level}" }
      volumes:
        - { name: "{service_name}_data", mountPath: /data }
    scaling:
      replicas: 1
      restart: always
      strategy: recreate
```

A template that serves web traffic has `spec.expose` with `port` and
`domain: "{domain}"`, and a required field `domain`. The user decides at the
deploy whether the service gets a public HTTPS route; without `spec.expose`
the switch is not shown. A service that does not speak HTTP adds
`protocol: tcp`; it is then reached over TLS on port 443.

`{key}` takes the value of the field `key`, `{version}` the chosen version.
Quote a text that starts with `{`. The manifest takes the
fields of a [service manifest](../internal/plane/manifest/schema.go) you write
yourself.

Use `strategy: recreate` for a template with volumes: blue-green would run two
containers on the same data.

Check your template with `go test ./tests/plane/template`.
