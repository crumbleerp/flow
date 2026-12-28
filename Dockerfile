# Build with dist/bin/linux as the context after scripts/package.sh.
FROM --platform=$BUILDPLATFORM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2 AS certificates

FROM scratch
ARG TARGETARCH
ARG VERSION
ARG REVISION
LABEL org.opencontainers.image.source="https://github.com/crumbleerp/flow" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.version="$VERSION" \
      org.opencontainers.image.revision="$REVISION"
COPY --from=certificates /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY ${TARGETARCH}/flow /flow
COPY ${TARGETARCH}/LICENSE /LICENSE
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/flow"]
CMD ["serve", "--listen", "0.0.0.0:8080"]
