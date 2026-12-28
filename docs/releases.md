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

## Quickstart archive

Each release ships `install.sh` pinned to its own version. The installer
checks the SHA-256 of `flow-quickstart.tar.gz`, creates `./flow-demo`,
runs the launcher and seeds one sales lead. It refuses to overwrite an
existing directory. The latest stable installer is available at
`https://github.com/crumbleerp/flow/releases/latest/download/install.sh`.

For an empty board, extract `flow-quickstart.tar.gz` into an empty
directory and run `./start` inside flow. The script reads image/VERSION,
generates a local database password with OpenSSL on first use, builds
the container from the bundled Linux binaries and starts Docker Compose.
Docker downloads PostgreSQL and the CA certificate layer. Only the image
subdirectory enters the build context. Keep .env private and retain it
with the database volume. The demo binds port 8080 on loopback.

The workflow runs `scripts/quickstart.sh "$version"` after packaging the CLI.
The optional second argument is the directory containing amd64 and arm64
binary folders. The third is the output directory. CI runs the installer against local release assets
outside the checkout and checks a scoped GraphQL request against its server.
Each archive has a separate `flow-quickstart.tar.gz.sha256` checksum.
