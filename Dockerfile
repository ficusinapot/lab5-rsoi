FROM arigaio/atlas@sha256:1cba0a901ca5db8bd402c68402607ed47f8eda894d6f865579f3ebaf3b015696 AS atlas
FROM mikefarah/yq:4.47.1 AS yq

FROM golang:1.27.5-alpine AS build
ARG SERVICE
WORKDIR /src/services/${SERVICE}
COPY modules/platform/go.* /src/modules/platform/
COPY services/${SERVICE}/go.* ./
RUN go mod download
COPY modules/platform /src/modules/platform
COPY services/${SERVICE} ./
RUN CGO_ENABLED=0 go build -o /app ./cmd/${SERVICE}

FROM alpine:3.23 AS runtime
ARG SERVICE
RUN adduser -D -u 10001 service
WORKDIR /app
RUN mkdir auth
COPY --from=build /app /usr/local/bin/app
COPY services/${SERVICE}/config.docker.yaml /app/config.yaml
USER service

FROM runtime AS gateway
ENTRYPOINT ["app"]
CMD ["--config", "/app/config.yaml"]

FROM runtime AS database
COPY --from=atlas --chmod=755 /atlas /usr/local/bin/atlas
COPY --from=yq /usr/bin/yq /usr/local/bin/yq
COPY services/${SERVICE}/migrations /app/migrations
COPY scripts/migrations.yaml /app/migrations.yaml
COPY --chmod=755 scripts/database-entrypoint.sh /usr/local/bin/database-entrypoint
COPY --chmod=755 scripts/migrate.sh /usr/local/bin/migrate
ENTRYPOINT ["database-entrypoint"]
CMD ["--config", "/app/config.yaml"]
