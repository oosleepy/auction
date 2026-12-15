FROM golang:1.26-alpine AS build
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum ./
RUN go mod download
RUN go install github.com/pressly/goose/v3/cmd/goose@v3.24.1
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/auction .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
WORKDIR /auction
COPY --from=build /out/auction ./auction
COPY --from=build /go/bin/goose /usr/local/bin/goose
COPY migrations ./migrations
COPY frontend ./frontend
EXPOSE 8080
USER 10001:10001
CMD ["/bin/sh", "-c", "goose -dir migrations postgres \"$POSTGRES_URL\" up && exec ./auction"]
