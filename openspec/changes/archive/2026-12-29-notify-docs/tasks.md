## 1. Workflow

- [x] 1.1 `.github/workflows/notify-docs.yml`: on push to main, `gh workflow run site.yml -R nrcrast/homelab -f source=idelia@${GITHUB_SHA::7}` with `GH_TOKEN: ${{ secrets.HOMELAB_DISPATCH }}`, `permissions: {}`, a concurrency group that cancels an older notify, a 5-minute timeout. Verify: `actionlint`.

## 2. Roll-out

- [x] 2.1 Commit and push only this change's files (asked first; another session works in idelia). Verify: the notify run goes green; a homelab run titled `site idelia@<sha>` deploys; the site's build stamp names the new idelia commit.
