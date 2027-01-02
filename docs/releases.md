# Releases

A tag `vX.Y.Z`, optionally with `-alpha.N`, `-beta.N` or `-rc.N`, starts the release workflow.

```sh
git tag v0.2.0-alpha.1
git push origin v0.2.0-alpha.1
```

It publishes:

| What | Where |
| --- | --- |
| `tidefly-plane`, `tidefly-agent` images | `ghcr.io/codifystudios/*` |
| `tidefly-plane` and `tidefly-installer` binaries with checksums | a draft GitHub release |

The tag has to be on `main`. The workflows need no secrets.

1. Push the tag and wait for the release workflow.
2. After the first release only: GitHub creates a package as private. Make both of them public in
   their settings, else no server can pull them.
3. Check the draft, then publish it.

## `latest`

The installer and the agent script pull `latest`. Publishing a release moves it, not pushing the
tag: to the newest stable release, and to pre-releases only as long as there is no stable one.

For a patch of an older version, untick "Set as the latest release" when publishing, since
`scripts/install.sh` takes the release GitHub marks that way.
