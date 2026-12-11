FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /server ./cmd/server && CGO_ENABLED=0 go build -o /bootstrap-admin ./cmd/bootstrap-admin
FROM alpine:3.22
RUN adduser -D -H app
USER app
COPY --from=build /server /server
COPY --from=build /bootstrap-admin /bootstrap-admin
EXPOSE 8080
ENTRYPOINT ["/server"]
