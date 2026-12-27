# Contributing

1. Set up the project: [docs/development.md](docs/development.md).
2. Read the [style guide](docs/style-guide.md). It builds on the Uber Go Style Guide.
3. Pick an [issue](https://github.com/codifystudios/tidefly/issues), or open one before larger work.
4. Branch from `main` and keep the pull request to one topic.

Before you open it:

```sh
moon run :test :lint :build
moon run web:check
```

After changing `internal/proto/agent.proto`, run `moon run backend:proto` and commit the result.

Commit messages are one line in the [Conventional Commits](https://www.conventionalcommits.org)
form. Report vulnerabilities as described in [SECURITY.md](SECURITY.md), never as an issue.
