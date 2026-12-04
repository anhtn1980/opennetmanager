# `onm-server` container image

One image for linux/amd64 and linux/arm64: the Go server with the web UI
embedded, on `gcr.io/distroless/static` (no shell, no package manager). Nothing
here publishes an image; releases and registry pushes are owner-only (gate G2).

## Targets (`make/image.mk`, need Docker with Buildx)

| Target | What it does |
|---|---|
| `make image` | Builds `onm-server:dev` for the local platform and prints build time and size. |
| `make image-multiarch` | Builds one archive per platform into `bin/image/` and loads them as `onm-server:ci-<arch>`. |
| `make image-verify` | Runs the amd64 image (`version`); checks user, entrypoint, file list, binary, embedded UI and history of both. |
| `make image-sbom` | Syft SPDX JSON for each image, and `onm-web.spdx.json` for the npm packages bundled into the UI. |
| `make image-scan` | Grype on each image and govulncheck on its binary; verdict by `tools/ci/vulngate` with `tools/ci/vuln-exceptions.yaml`. |

The last three read the output of `image-multiarch`; `image-scan` also needs the
binaries that `image-verify` copies out. `ci-image.yml` runs all five on every
pull request.

The image build always builds the UI first and compiles the server against it.
A binary holds those files only once `cmd/onm-server` imports package `web`;
until then `image-verify` prints `NOT CHECKED` for the embedded UI.

## Running the image

- Entry point `/onm-server`, no default command: pass one, for example
  `docker run --rm onm-server:dev version`.
- Runs as `65532:65532`. Meant to run with a read-only root filesystem,
  `no-new-privileges` and all capabilities dropped (SEC-073).
- `/var/lib/onm` (default `data_dir`) belongs to that user: mount a volume there.

## Base images

Pinned by digest in the Dockerfile and in `make/image.mk` (SEC-081). Dependabot
proposes Dockerfile updates; the tool images in `make/image.mk` are updated by
hand. Update a tag and its digest together, using the digest of the multi-arch
index:

```sh
docker buildx imagetools inspect gcr.io/distroless/static-debian13:nonroot
```
