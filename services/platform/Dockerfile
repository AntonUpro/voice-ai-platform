# Сборка Go-приложения использует только зависимости из репозиторного vendor/.
FROM golang:1.27.4-alpine AS build
WORKDIR /src
# Сначала копируем манифесты и vendor для корректного кэширования Docker-слоёв.
COPY go.mod go.sum go.work go.work.sum ./
COPY vendor/ ./vendor/
# Исходники копируются после зависимостей, чтобы их изменения не сбрасывали слой vendor.
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/platform ./services/platform

# В финальном образе оставляем только компактный исполняемый файл.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/platform /platform
USER nonroot:nonroot
ENTRYPOINT ["/platform"]
