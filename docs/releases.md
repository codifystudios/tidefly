# Releases

A tag `vX.Y.Z`, optionally with `-alpha.N`, `-beta.N` or `-rc.N`, starts the release workflow.

```sh
git tag v0.2.0-alpha.1
git push origin v0.2.0-alpha.1
```

It publishes:

| What | Where |
| --- | --- |
| `tidefly-plane`, `tidefly-agent`, `tidefly-ui` images | Docker Hub (`tidefly/*`), the dashboard also on ghcr.io |
| `tidefly-plane` and `tidefly-tui` binaries with checksums | a draft GitHub release |

The workflow needs the secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN`. Check the draft, then
publish it.

The update check compares alpha numbers as text: after `alpha.9` it does not see `alpha.10`.
