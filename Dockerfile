# syntax=docker/dockerfile:1
FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/studio ./cmd/studio \
 && CGO_ENABLED=0 GOOS=linux go build -o /out/worker ./cmd/worker

FROM gcr.io/distroless/static-debian12:nonroot AS studio
WORKDIR /
COPY --from=build /out/studio /studio
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/studio"]

FROM gcr.io/distroless/static-debian12:nonroot AS worker
WORKDIR /
COPY --from=build /out/worker /worker
USER nonroot:nonroot
ENTRYPOINT ["/worker"]
