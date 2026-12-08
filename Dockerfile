FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/zepp-mcp ./cmd/zepp-mcp

FROM alpine:3.25
LABEL io.modelcontextprotocol.server.name="io.github.kondratjev/zepp-mcp-go"
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 10001 app \
    && adduser -D -H -u 10001 -G app app \
    && mkdir -p /home/app/.zepp-mcp \
    && chown -R app:app /home/app
COPY --from=build /out/zepp-mcp /usr/local/bin/zepp-mcp
USER app
WORKDIR /home/app
ENV HOME=/home/app
VOLUME ["/home/app/.zepp-mcp"]
EXPOSE 8000
ENTRYPOINT ["/usr/local/bin/zepp-mcp"]
