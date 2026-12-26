FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /labapi .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /labapi /labapi
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/labapi"]
