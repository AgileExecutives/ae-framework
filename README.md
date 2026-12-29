# ae-framework

AE Framework is a modular Go repository with a Vue frontend and an integration test server.

## Required toolchain

- Go 1.26
- Node.js 26
- npm
- Docker with Buildx for OCI builds
- Playwright Chromium for frontend end-to-end tests

Install Playwright Chromium with:

```bash
cd core-frontend
npx playwright install --with-deps chromium
```

## Test commands

```bash
make test
make smoke-server-test
```

Go module tests and frontend test categories run independently in CI. `make test` is the aggregate local and CI gate.

## Releasing modules

See [Release checklist](docs/release-checklist.md).