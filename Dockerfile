# syntax=docker/dockerfile:1.7
ARG GO_VERSION=1.26.6
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=""
RUN apk add --no-cache ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    LDFLAGS="-s -w"; \
    if [ -n "$VERSION" ]; then LDFLAGS="$LDFLAGS -X main.version=$VERSION"; fi; \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -buildvcs=false -ldflags="$LDFLAGS" -o /out/launch ./cmd/launch
RUN mkdir -p /out/data/uploads && chmod 0700 /out/data/uploads

FROM scratch
ARG VERSION=""
LABEL org.opencontainers.image.title="Licentivo Launch" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.licenses="SEE LICENSE IN /LICENSE"
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/launch /launch
COPY --from=build --chown=65532:65532 /out/data/ /var/lib/licentivo-launch/
COPY LICENSE /LICENSE
COPY third_party /third_party
USER 65532:65532
ENV LAUNCH_UPLOAD_DIR=/var/lib/licentivo-launch/uploads \
    TMPDIR=/var/lib/licentivo-launch/uploads
EXPOSE 8080
ENTRYPOINT ["/launch"]
CMD ["serve"]
