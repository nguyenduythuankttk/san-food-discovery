FROM golang:1.26-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /api ./cmd/api

FROM alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f
# tzdata: giờ trả về và thống kê theo ngày dùng múi giờ máy (TZ trong docker-compose.yml)
RUN apk add --no-cache tzdata
COPY --from=build /api /usr/local/bin/api
RUN mkdir -p /data/uploads && chown nobody:nobody /data/uploads
USER nobody
EXPOSE 8080
CMD ["api"]
