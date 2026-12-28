# Releasing

A release is a version tag on a commit of `main`:

```sh
git checkout main && git pull
git tag v1.2.0
git push origin v1.2.0
```

The tag runs `.github/workflows/release.yml`, which:

1. Checks that the tag is on `main` and runs CI on it.
2. Builds the image for amd64 and arm64 and pushes `1.2.0`, `1.2` and `latest` to `ghcr.io/lcodes-dev/sesamemail`.
3. Deploys the same commit to Laravel Cloud through its deploy hook. Cloud builds that commit from source with its own build commands, as before. The image is only for self-hosting, and Cloud never uses it.
4. Publishes a GitHub release with `deploy/compose.yml` attached (the same file the docs show), after the image is out.

Only `vX.Y.Z` tags release. Merging into `main` deploys nothing.

## Before a release

Refresh the list of throwaway email domains that sign-up forms refuse and imports flag. It comes from the npm package [disposable-email-domains](https://www.npmjs.com/package/disposable-email-domains) (MIT):

```sh
npm pack disposable-email-domains --silent | xargs tar -xzf
node -e 'const p = "./package/"; console.log([...new Set([...require(p + "index.json"), ...require(p + "wildcard.json")])].sort().join("\n"))' \
  | gzip -9 > mailbox/disposable.txt.gz
rm -r package disposable-email-domains-*.tgz
go test ./mailbox
```

When the AWS permissions changed (`TemplateVersion` in `aws/iam`), the new template is published by the hourly schedule. Running `aws:publish-template` after deploying does it right away.

## One-time setup

**Laravel Cloud.** In the production environment, open Settings → Deployments, turn off *Push to deploy*, turn on *Deploy hook*, and copy its URL. In the GitHub repository, under Settings → Secrets and variables → Actions, add it as the secret `LARAVEL_CLOUD_DEPLOY_HOOK`.

**GitHub Container Registry.** After the first release, open the `sesamemail` package under the organization's Packages, and in Package settings set its visibility to Public.

