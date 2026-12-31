FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY web ./web
RUN go test ./... && go vet ./...
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /stackkeeper .

FROM docker:28-cli
COPY --from=build /stackkeeper /usr/local/bin/stackkeeper
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/stackkeeper"]
