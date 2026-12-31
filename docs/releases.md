# Releases

A tag `vX.Y.Z`, optionally with `-alpha.N`, `-beta.N` or `-rc.N`, starts the release workflow.

```sh
git tag v0.2.0-alpha.1
git push origin v0.2.0-alpha.1
```

It publishes:

| What | Where |
| --- | --- |
| `tidefly-plane`, `tidefly-agent`, `tidefly-ui` images | `ghcr.io/codifystudios/*` |
| `tidefly-plane` and `tidefly-installer` binaries with checksums | a draft GitHub release |

The workflow needs no secrets. GitHub creates a package as private: after the first release, make
the three of them public in their settings, else no server can pull them. Check the draft, then
publish it.
