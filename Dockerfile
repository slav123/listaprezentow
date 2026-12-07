FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server && mkdir /out/data

FROM gcr.io/distroless/static-debian12:nonroot
ENV DB_PATH=/data/prezenty.db ADDR=:8080 SECURE_COOKIE=1
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build /out/server /server
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/server"]
