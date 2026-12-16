# brown-engine: the Go front door for the BROWN App's calls to the LOK POS
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /brown-engine ./cmd/brown-engine

FROM alpine:3.20
RUN adduser -D -H engine
COPY --from=build /brown-engine /usr/local/bin/brown-engine
USER engine
ENV PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=5 CMD ["brown-engine", "healthcheck"]
ENTRYPOINT ["brown-engine"]
