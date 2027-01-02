# Contributing

Thank you for helping. Small pull requests are as welcome as large ones.

## Find something to do

- [good first issue](https://github.com/codifystudios/tidefly/labels/good%20first%20issue): small
  and self-contained, with a place to start.
- [help wanted](https://github.com/codifystudios/tidefly/labels/help%20wanted): larger, talk about
  the approach in the issue first.
- An issue with an assignee is taken. Before you start on a free one, comment `/assign` or
  "Taking this" on it, so that it becomes yours and two people do not build the same.
- For anything without an issue that is more than a small fix, open one first.

A new service template is one YAML file and needs no Go: see
[templates/README.md](templates/README.md).

## Set up

[docs/development.md](docs/development.md) has the tools and the first run.
[docs/architecture.md](docs/architecture.md) shows how the parts fit together.

## Write it

- Follow the [style guide](docs/style-guide.md). It builds on the Uber Go Style Guide.
- A new behaviour and a fixed bug come with a test, under `tests/`.
- Keep a pull request to one topic and branch from `main`.

## Using AI

AI tools are welcome, as long as you understand the code you send. You are its author:

- Read every line before you open the pull request, and be able to say why it is there.
- Run it. A test that was only compiled, or skipped because there was no database, does not count.
- Say under "How it was tested" what you really ran.
- Answer review comments yourself, from what you know about the change.

We may close a pull request that does not meet this.

## Before you open the pull request

```sh
moon run :test :lint :build
moon run web:check            # if you changed the dashboard
```

If you changed how containers are run, test against a real runtime, see
[runtime tests](docs/development.md#runtime-tests). After changing `internal/proto/agent.proto`, run
`moon run backend:proto` and commit the result.

Commit messages are one line in the [Conventional Commits](https://www.conventionalcommits.org)
form. CI runs on a pull request from a fork once a maintainer approves it.

Report vulnerabilities as described in [SECURITY.md](SECURITY.md), never as an issue.
