# Container image targets (owned by CARD-M1-45; ADR-009, SPEC-004 SEC-081,
# SEC-083). Details: deploy/docker/README.md. All need Docker with Buildx; they
# are not part of "make build" or "make check". Nothing here pushes an image.

DOCKER          ?= docker
DOCKERFILE      := deploy/docker/Dockerfile
IMAGE           ?= onm-server
IMAGE_TAG       ?= dev
IMAGE_ARCHS     ?= amd64 arm64
IMAGE_BUILDER   ?= onm-image
IMAGE_OUT       := $(BIN_DIR)/image
IMAGE_BUILD_ARGS = --build-arg VERSION="$(VERSION)" --build-arg COMMIT="$(COMMIT)" --build-arg DATE="$(DATE)"

# Tools run as containers, pinned by digest. All are Apache-2.0 and none is
# shipped.
BUILDKIT_IMAGE := docker.io/moby/buildkit:v0.35.1@sha256:baf6138eb8c37644800c7c913fba051e840ebb9ba13eaf92d92ef9a1712d0b4c
SYFT_IMAGE     := docker.io/anchore/syft:v1.57.2@sha256:e97e20b6e6d1699c60296b66ab337941724f9bd06ac279d893eda89601fc4b2a
GRYPE_IMAGE    := docker.io/anchore/grype:v0.122.1@sha256:661583704a253c0448ed63998b5ea2cd9d5a76ee71eedc4aed439b8ce3e93a1c

SYFT  = $(DOCKER) run --rm -e SYFT_CHECK_FOR_APP_UPDATE=false
# The vulnerability database is kept in a named volume between runs.
GRYPE = $(DOCKER) run --rm -e GRYPE_CHECK_FOR_APP_UPDATE=false -e GRYPE_DB_CACHE_DIR=/db -v onm-grype-db:/db
IMAGECHECK = $(GO) run ./deploy/docker/imagecheck

.PHONY: image image-builder image-multiarch image-verify image-sbom image-scan

# The image for the platform of the local Docker daemon, loaded into it.
image:
	@start=$$(date +%s); \
	$(DOCKER) buildx build $(IMAGE_BUILD_ARGS) -f $(DOCKERFILE) -t $(IMAGE):$(IMAGE_TAG) --load . || exit 1; \
	echo "image build time: $$(( $$(date +%s) - start )) s"; \
	$(DOCKER) image inspect --format 'image size: {{.Size}} bytes ({{.Os}}/{{.Architecture}})' $(IMAGE):$(IMAGE_TAG)

image-builder:
	@$(DOCKER) buildx inspect $(IMAGE_BUILDER) >/dev/null 2>&1 || \
	$(DOCKER) buildx create --name $(IMAGE_BUILDER) --driver docker-container --driver-opt image=$(BUILDKIT_IMAGE)

# One archive per platform in bin/image, also loaded as $(IMAGE):ci-<arch>. The
# checks below read these.
image-multiarch: image-builder
	@mkdir -p $(IMAGE_OUT)
	@set -e; for arch in $(IMAGE_ARCHS); do \
		start=$$(date +%s); \
		$(DOCKER) buildx build --builder $(IMAGE_BUILDER) --platform linux/$$arch --provenance=false \
			$(IMAGE_BUILD_ARGS) -f $(DOCKERFILE) -t $(IMAGE):ci-$$arch \
			--output type=docker,dest=$(IMAGE_OUT)/onm-server-$$arch.tar . ; \
		echo "linux/$$arch build time: $$(( $$(date +%s) - start )) s"; \
		$(DOCKER) load -i $(IMAGE_OUT)/onm-server-$$arch.tar; \
	done

# Runs the amd64 image and inspects both. Also copies each binary out of its
# image to bin/image, where image-scan reads it.
image-verify:
	DOCKER="$(DOCKER)" GO="$(GO)" IMAGE="$(IMAGE)" IMAGE_OUT="$(IMAGE_OUT)" IMAGE_ARCHS="$(IMAGE_ARCHS)" \
	EXPECT_VERSION="$(VERSION)" EXPECT_COMMIT="$(COMMIT)" sh deploy/docker/verify.sh

# SPDX JSON for each image (SEC-083). Syft cannot see the npm packages bundled
# into the embedded UI, so their production set is listed separately from the
# lockfile.
image-sbom:
	@set -e; for arch in $(IMAGE_ARCHS); do \
		out=$(IMAGE_OUT)/onm-server-$$arch.spdx.json; \
		$(SYFT) -v "$(CURDIR)/$(IMAGE_OUT):/work:ro" $(SYFT_IMAGE) \
			docker-archive:/work/onm-server-$$arch.tar -q -o spdx-json > $$out; \
		$(IMAGECHECK) sbom -in $$out -require stdlib,github.com/anhtn1980/opennetmanager,tzdata; \
	done
	$(SYFT) -v "$(CURDIR)/web/package-lock.json:/work/package-lock.json:ro" $(SYFT_IMAGE) \
		file:/work/package-lock.json -q -o spdx-json > $(IMAGE_OUT)/onm-web.spdx.json
	$(IMAGECHECK) sbom -in $(IMAGE_OUT)/onm-web.spdx.json -require react,react-dom

# Grype scans each image; govulncheck (make/security.mk) scans the binary taken
# from it. tools/ci/vulngate gives the verdict, with the same threshold and
# exceptions file as the source scan (SEC-080).
image-scan:
	@# GOVULNCHECK comes from security.mk, which make reads after this file.
	@$(MAKE) --no-print-directory $(GOVULNCHECK)
	@set -e; for arch in $(IMAGE_ARCHS); do \
		echo "== scan linux/$$arch"; \
		$(GRYPE) -v "$(CURDIR)/$(IMAGE_OUT):/work:ro" $(GRYPE_IMAGE) \
			docker-archive:/work/onm-server-$$arch.tar -q -o json > $(IMAGE_OUT)/grype-$$arch.json; \
		$(IMAGECHECK) grype2osv -in $(IMAGE_OUT)/grype-$$arch.json -out $(IMAGE_OUT)/grype-$$arch.osv.json; \
		"$(CURDIR)/$(GOVULNCHECK)" -mode binary -format json $(IMAGE_OUT)/onm-server-$$arch > $(IMAGE_OUT)/govulncheck-$$arch.json; \
		$(GO) run ./tools/ci/vulngate -govulncheck $(IMAGE_OUT)/govulncheck-$$arch.json -osv $(IMAGE_OUT)/grype-$$arch.osv.json; \
	done
