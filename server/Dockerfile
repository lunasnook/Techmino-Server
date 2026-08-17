FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /techmino-server .

FROM alpine:3.20
RUN adduser -D -H techmino
USER techmino
COPY --from=build /techmino-server /usr/local/bin/techmino-server
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/techmino-server"]
