# Release checklist

Use this checklist before publishing ae-framework modules or the server-test OCI image.

## Prepare

- Confirm the intended API changes and affected modules.
- Keep `serverbase` and shared-module versions synchronized.
- Add matching tags to `serverbase` and every shared module whose public API changed.
- Preserve local sibling `replace` directives for development unless explicitly testing external consumption.
- Run `make test`.
- Run `make smoke-server-test`.

## OCI image

The build workflow publishes `docker.io/unburdy/unburdy`.

Configure these GitHub repository secrets before publishing:

- `DOCKERHUB_TOKEN`: Docker Hub access token

The Docker Hub account name is fixed to `unburdy`.

## Verify external consumers

Before publishing, create a clean temporary consumer outside the ae-framework repository. Do not checkout sibling repositories:

```bash
mkdir -p /tmp/ae-framework-consumer
cd /tmp/ae-framework-consumer
go mod init example.com/ae-framework-consumer
go get github.com/AgileExecutives/ae-framework/serverbase@<tag>
go mod tidy
go test ./...
```

Remove sibling `replace` paths in published Go modules and verify `go mod download` succeeds without a local sibling checkout.

## Recommended module tags

Go module consumers use tags. Prefix tags with the module path:

```bash
git tag -a serverbase/v0.2.0 -m "serverbase v0.2.0"
git tag -a shared-modules/booking/v0.2.0 -m "shared-modules/booking v0.2.0"
git push origin serverbase/v0.2.0 shared-modules/booking/v0.2.0
```

Adapt the tag prefix and version to each module's package-specific policy.

If a module embeds serverbase or shared-module APIs, publish its matching compatible version before consumers update their dependency graph.
