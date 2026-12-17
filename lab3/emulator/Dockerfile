# --- етап збірки ---
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY *.go ./
# статичний бінарник без libc, щоб працював у distroless
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /emulator .

# --- фінальний образ: лише бінарник, CA-сертифікати і конфіг, користувач не root ---
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /emulator /app/emulator
COPY sensors.json /app/sensors.json
ENV CONFIG_PATH=/app/sensors.json
USER nonroot:nonroot
ENTRYPOINT ["/app/emulator"]
