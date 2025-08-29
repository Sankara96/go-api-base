# ----- Build Stage (Using Alpine only for building) -----
FROM golang:1.21-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w" -o /out/nuage-go-api ./cmd/server


# ----- Final Stage (Using Distroless for minimal attack surface) -----
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/nuage-go-api /app/nuage-go-api
USER nonroot:nonroot
EXPOSE 8080

ENTRYPOINT ["/app/nuage-go-api"]