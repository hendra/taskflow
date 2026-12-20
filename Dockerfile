# syntax=docker/dockerfile:1
FROM golang:1.25-alpine AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/taskflow ./cmd/taskflow

FROM node:22-alpine AS dashboard-build
WORKDIR /src
COPY apps/dashboard ./apps/dashboard
WORKDIR /src/apps/dashboard
RUN if [ -f package.json ]; then npm ci 2>/dev/null || npm install; npm run build; else mkdir -p dist && echo '<!doctype html><html><body><p>Dashboard not built</p></body></html>' > dist/index.html; fi

FROM alpine:3.20
RUN addgroup -S taskflow && adduser -S taskflow -G taskflow
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata wget
COPY --from=build /out/taskflow /usr/local/bin/taskflow
COPY --from=build /src/migrations /app/migrations
COPY --from=dashboard-build /src/apps/dashboard/dist /app/apps/dashboard/dist
ENV TASKFLOW_DASHBOARD_DIR=/app/apps/dashboard/dist
USER taskflow
EXPOSE 8080
ENTRYPOINT ["taskflow"]
CMD ["serve"]
