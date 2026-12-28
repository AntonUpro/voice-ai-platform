# Сборка Go-приложения использует только зависимости из репозиторного vendor/.
FROM golang:1.27.4-alpine AS build
WORKDIR /src
# Сначала копируем манифесты и vendor для корректного кэширования Docker-слоёв.
COPY go.mod go.sum go.work go.work.sum ./
COPY vendor/ ./vendor/
# Исходники копируются после зависимостей, чтобы их изменения не сбрасывали слой vendor.
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api-gateway ./services/api-gateway

# В финальный образ добавляем приложение и OpenAPI-файл для HTTP gateway.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/api-gateway /api-gateway
COPY api/openapi/openapi.swagger.json /app/api/openapi/openapi.swagger.json
USER nonroot:nonroot
ENTRYPOINT ["/api-gateway"]
