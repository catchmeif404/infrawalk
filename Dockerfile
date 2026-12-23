# Read-only MCP server over stdio. Without a mount it serves the fictional demo map:
#   docker build -t infrawalk .
#   docker run -i --rm infrawalk
#   docker run -i --rm -v "$PWD:/map:ro" infrawalk
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/infrawalk ./cmd/infrawalk

FROM alpine:3.22
RUN adduser -D -u 10001 infrawalk
COPY --from=build /out/infrawalk /usr/local/bin/infrawalk
COPY LICENSE NOTICE /licenses/
COPY examples/demo /map
USER infrawalk
ENTRYPOINT ["infrawalk", "mcp", "--read-only", "/map"]
