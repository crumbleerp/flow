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
