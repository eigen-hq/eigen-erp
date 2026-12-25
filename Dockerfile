# One program with the page in it. The page and the program are built on the build machine and
# cross-compiled, so one build makes amd64 and arm64 without emulation.
FROM --platform=$BUILDPLATFORM node:26.13.1-trixie-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5 AS page
WORKDIR /src
COPY package.json package-lock.json ./
COPY kit/web kit/web
RUN npm ci --no-audit --no-fund
COPY svelte.config.js tsconfig.json vite.config.ts brand.json ./
# A letter on the page looks like the one that goes out.
COPY internal/paper/font internal/paper/font
COPY web web
RUN npm run build
# The license of every package the page ships; of one without a file, its package.json.
RUN npm ls --omit=dev --all --parseable | tail -n +2 | while read -r dir; do \
      to="/notices/page/${dir#/src/}" && mkdir -p "$to" && \
      find -L "$dir" -maxdepth 1 -type f \( -iname 'LICEN[CS]E*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) -exec cp {} "$to/" \; && \
      { [ -n "$(ls "$to")" ] || cp "$dir/package.json" "$to/"; }; \
    done

FROM --platform=$BUILDPLATFORM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY kit/go.mod kit/go.sum kit/
RUN go mod download
COPY kit kit
COPY internal internal
COPY main.go brand.json ./
COPY --from=page /src/dist dist
ARG TARGETOS TARGETARCH VERSION=dev
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -X main.version=$VERSION" -o /out/erp .
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' . | sort -u | while read -r mod dir; do \
      to="/out/notices/go/$mod" && mkdir -p "$to" && \
      find "$dir" -maxdepth 1 -type f \( -iname 'LICEN[CS]E*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) -exec cp {} "$to/" \; && \
      [ -n "$(ls "$to")" ] || { echo "no license file in $mod" >&2; exit 1; }; \
    done
# The PDF reader compiles itself once per kind of machine, which takes seconds and 330 MB of memory. It is
# done here, for the other kind in an emulator, so that no cell has to. GODEBUG as in kit/scan: for every
# machine of a kind.
ARG BUILDARCH
RUN mkdir -p /out/data /out/pdf && \
    case "$TARGETARCH" in amd64) plain=cpu.bmi1=off as=x86_64 ;; arm64) plain=cpu.atomics=off as=aarch64 ;; *) echo "no $TARGETARCH" >&2; exit 1 ;; esac && \
    if [ "$TARGETARCH" = "$BUILDARCH" ]; then as=; else apt-get update -q && apt-get install -yq --no-install-recommends qemu-user; fi && \
    GODEBUG=$plain,asyncpreemptoff=1 PDF_CACHE=/out/pdf ${as:+qemu-$as} /out/erp read-pdf </dev/null >/dev/null && \
    [ -n "$(find /out/pdf -type f)" ]

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
LABEL org.opencontainers.image.source=https://github.com/eigen-hq/eigen-erp \
      org.opencontainers.image.licenses=AGPL-3.0-only
COPY --from=build /out/erp /erp
COPY --from=build /out/notices /notices
COPY --from=page /notices/page /notices/page
COPY LICENSE /notices/LICENSE
COPY internal/fints/LICENSE /notices/go/github.com/BergerAPI/go-fints/LICENSE
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build --chown=65532:65532 /out/pdf /pdf
ENV DATA_DIR=/data PDF_CACHE=/pdf PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s CMD ["/erp", "healthy"]
ENTRYPOINT ["/erp"]
