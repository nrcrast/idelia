# The idelia server; docs/server.md tells how to run it. mpv isn't in it.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/idelia ./cmd/idelia && mkdir /out/data

# It has certificates and time zones, and no shell.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/idelia /usr/local/bin/idelia
COPY --from=build --chown=nonroot:nonroot --chmod=700 /out/data /data
ENV IDELIA_DATA=/data
VOLUME /data
EXPOSE 4534
ENTRYPOINT ["/usr/local/bin/idelia"]
CMD ["serve", "--listen", ":4534"]
