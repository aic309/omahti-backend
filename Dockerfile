# Build stage: compile the binary.
FROM golang:1.27-alpine AS build

WORKDIR /src

# Copy the module files first so the dependency download is cached and only
# repeats when they actually change.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CGO_ENABLED=0 produces a static binary, so the final image needs no C library.
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /bin/api ./cmd/api

# Run stage: just the binary, nothing else. Nothing to exploit and a small image.
FROM gcr.io/distroless/static-debian12

COPY --from=build /bin/api /api

# Run as a non-root user.
USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/api"]
