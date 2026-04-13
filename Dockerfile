# FlowDSL Runtime — Go
FROM golang:1.21-alpine AS build
WORKDIR /app
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o flowdsl-runtime ./cmd/flowdsl-runtime

# ─── Production stage ──────────────────────────────────────────────
FROM alpine:3.19 AS prod
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /app/flowdsl-runtime .
EXPOSE 9000
CMD ["./flowdsl-runtime"]
