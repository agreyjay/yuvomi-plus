FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY server ./server
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /plus ./server && mkdir -p /data

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build --chown=1000:1000 /data /data
COPY --from=build /plus /plus
USER 1000:1000
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD ["/plus","health"]
ENTRYPOINT ["/plus"]
