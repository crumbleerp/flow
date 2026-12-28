# Distribution

## Local archives and container

Use Go 1.26.3, Bash, tar, zip and Docker Buildx. From a clean checkout
run the following commands. Use a fresh output directory for each build.

~~~sh
scripts/package.sh v0.1.0-rc.0 dist
docker buildx build --load -t flow:local -f Dockerfile \
  --build-arg VERSION=v0.1.0-rc.0 --build-arg REVISION="$(git rev-parse HEAD)" dist/bin/linux
docker run --rm --read-only flow:local --version
docker run --rm --read-only -v "$PWD/examples:/examples:ro" flow:local validate -c /examples/sales/flow.yaml
~~~

The script requires a tag of the form vMAJOR.MINOR.PATCH with an optional
-alpha.N, -beta.N or -rc.N suffix. The second argument defaults to dist.
It compiles static binaries for Linux, macOS and Windows on amd64 and arm64.
Each archive under assets contains the CLI and Apache license. Untagged
source builds print `flow version dev`.

The Dockerfile uses the Linux output directory as its build context. Both
platforms use the same binaries as the archives. The image contains the CLI,
license and CA certificates. It runs as UID and GID 65532 and has no shell.
Mount configuration files read-only and make them readable by this UID.
Supply FLOW_DATABASE_URL and optional S3 credentials at runtime. Use a
container-accessible PostgreSQL address. Never bake credentials into an image.

~~~sh
docker run --rm --env-file .env -v "$PWD/examples:/examples:ro" flow:local migrate apply -c /examples/sales/flow.yaml
docker run -d --name flow --read-only --env-file .env -p 127.0.0.1:8080:8080 flow:local
docker exec flow /flow migrate status
~~~

The default command serves /graphql on port 8080. Apply migrations separately
before starting a new server. See [upgrade instructions](migrations.md).

## GitHub Actions

Pushes to main and pull requests run the test suite and build a
`flow-distribution` artifact retained for seven days. Preview builds use
v0.0.0-rc.RUN_NUMBER. Download the artifact from the Checks run, extract
it and run `sha256sum --check SHA256SUMS` inside the extracted directory.
It includes six CLI archives, the two npm tarballs and flow.oci.tar
with the Linux amd64 and arm64 images.

A push of a matching version tag runs both jobs again. Only after both
succeed does the release job verify checksums, copy the OCI archive to
`ghcr.io/crumbleerp/flow:<tag>` and attach all files to a GitHub Release
with generated notes. Stable tags also update latest. Prereleases leave
latest untouched. Publish stable tags in ascending order. The repository
token needs package and contents write permissions for this job. Check
the visibility of the GHCR package after the first release.

The archive step gives both SDKs the tag version without its leading v
and pins the Nuxt dependency to that exact SDK version. The checkout is
unchanged. To reproduce locally run `pnpm --dir sdk build` after installing
dependencies, then `node scripts/pack-sdk.mjs v0.1.0-rc.0 dist/assets`
after building the matching binary archives.

After the GitHub Release succeeds, the npm job publishes `@crumbleerp/flow`
and then `@crumbleerp/flow-nuxt` from the verified release archives.
Stable versions use `latest` and prereleases use `next`. Both packages trust
GitHub Actions OIDC for `crumbleerp/flow` and workflow `checks.yml`.
Only the npm job has `id-token: write`. It publishes with provenance.
Update both trusted publishers in npm before renaming the workflow or repository.

If npm fails after the release, rerun just the failed job. It skips an existing
version only when the registry SHA-512 matches the exact archive. A mismatch
stops the job. Investigate the discrepancy before cutting a new version.

## Self-hosted server

`scripts/server.sh "$version"` packages the release binaries, Dockerfile,
license, Compose configuration and initial board in `flow-server.tar.gz`.
The second argument defaults to `dist/bin/linux` and the third to `dist/assets`.
The packaged Compose file builds from `./image` instead of pulling from GHCR.
Only the binary directory enters the build context. The release installer
pins the version and SHA-256 of this archive.

Run [the installer](../README.md#install-flow) once per host. It creates
`/opt/flow` with mode 0700 and writes a random password to `.env` with
mode 0600. Set `FLOW_DIR` to choose a different absolute path. An existing
path stops installation before any changes. The Compose project name
defaults to the directory name. Keep it stable to reuse the same volume.

On startup PostgreSQL must become healthy before the migration runs. Flow
starts after the migration succeeds. The installer verifies the HTTP
endpoint rejects an unauthenticated request with 401. Check failures with
`docker compose logs db migrate flow` in the installation directory.
CI checks the empty board, writes a record, recreates the containers
and reads the record through authenticated GraphQL.

Enable Docker startup on boot. Both long-running services have the
`unless-stopped` restart policy. To stop and resume manually, run
`docker compose down` and `docker compose up -d --wait` in the same
directory. The `-v` option to down deletes the database volume.

Before upgrading, back up PostgreSQL, the active YAML, and the credentials.
Extract the new server archive separately, review Compose changes and
replace the image directory and Compose file in the original installation.
Preserve `.env`, `flow.yaml` and the project name. Run
`docker compose build`, review `docker compose run --rm migrate migrate plan -c /flow.yaml`
and run `docker compose up -d --wait` to apply the migration and start Flow.
See [migration constraints](migrations.md) before changing a live schema.
