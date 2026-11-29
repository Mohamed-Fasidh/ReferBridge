FROM golang:1.24-alpine AS build
WORKDIR /src
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -o /server .
FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=build /server /server
USER 65534
EXPOSE 8080
CMD ["/server"]
