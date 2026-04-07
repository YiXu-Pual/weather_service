FROM golang:1.25-alpine AS builder
WORKDIR /app

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o weather-service .

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /app/weather-service /app/weather-service
COPY --from=builder /app/web /app/web

EXPOSE 8080
CMD ["/app/weather-service"]
