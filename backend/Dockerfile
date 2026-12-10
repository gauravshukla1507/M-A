FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/accreta ./cmd/server

FROM alpine:3.20
RUN adduser -D -u 10001 accreta && mkdir /data && chown accreta /data
USER accreta
COPY --from=build /out/accreta /accreta
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/accreta"]
