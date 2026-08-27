FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/relay ./cmd/relay
FROM alpine:3.20
RUN adduser -D -u 10001 relay
COPY --from=build /out/relay /usr/local/bin/relay
USER relay
EXPOSE 8080
EXPOSE 4433/udp
ENTRYPOINT ["/usr/local/bin/relay"]
