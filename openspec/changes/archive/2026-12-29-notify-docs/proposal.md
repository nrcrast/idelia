# Proposal

## Why

idelia's docs and development history are also shown on the docs site on the NAS (homelab). Without a notice from idelia, its changes reach that site only with the nightly build.

## What Changes

- **`.github/workflows/notify-docs.yml`:** on every push to main, starts homelab's site workflow:

  `gh workflow run site.yml -R nrcrast/homelab -f source=idelia@<short sha>`

  Every commit changes idelia's History page, so it runs on every push, not only on docs changes.
  - **The token:** `HOMELAB_DISPATCH`, a fine-grained token that can only start workflows in homelab (Actions read and write), stored as an idelia secret.
  - **Its job:** has no `GITHUB_TOKEN` permissions and checks nothing out.
  - **Rapid pushes:** a newer push cancels an older notify still running.
  - **The repo is public:** the workflow runs only for pushes to main, and GitHub never gives secrets to pull requests from forks, so the token isn't exposed.

idelia's docs, its public Pages site (cra.st/idelia) and its Jekyll setup don't change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. No idelia spec covers CI or its docs site; this change declares `skip_specs`.

## Impact

- **New:** `.github/workflows/notify-docs.yml`. No code or docs change.
- **After the push:** each push to idelia's main starts a homelab run; the NAS site shows it within a few minutes.
