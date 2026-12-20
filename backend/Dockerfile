FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/htadmin ./cmd/htadmin \
    && mkdir /out/data

FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/server /server
# CLI správce (SPEC-admin.md): docker compose exec backend /htadmin ...
COPY --from=build /out/htadmin /htadmin
COPY --from=build --chown=65532:65532 /out/data /data
# DB_PATH míří na volume; vlastníkem /data musí být uid 65532 (nonroot)
ENV DB_PATH=/data/happytime.db LISTEN_ADDR=:8080
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
