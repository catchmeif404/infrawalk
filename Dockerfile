# Read-only MCP server over stdio. Without a mount it serves the fictional demo map:
#   docker build -t infrawalk .
#   docker run -i --rm infrawalk
#   docker run -i --rm -v "$PWD:/map:ro" infrawalk
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w" -o /out/infrawalk ./cmd/infrawalk

FROM alpine:3.22
LABEL org.opencontainers.image.source="https://github.com/catchmeif404/infrawalk" \
      org.opencontainers.image.licenses="Apache-2.0" \
      io.modelcontextprotocol.server.name="io.github.catchmeif404/infrawalk"
COPY --from=build /out/infrawalk /usr/local/bin/infrawalk
COPY LICENSE NOTICE /licenses/
COPY examples/demo /map
USER 10001
ENTRYPOINT ["infrawalk", "mcp", "--read-only", "/map"]
