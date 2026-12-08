FROM golang:1.27.4-alpine AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-X github.com/cassa10/kaizen-gaucho/backend/internal/platform/config.Version=${VERSION}" -o /app/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-X github.com/cassa10/kaizen-gaucho/backend/internal/platform/config.Version=${VERSION}" -o /app/kaizen ./cmd/kaizen

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /app/api /app/api
COPY --from=build /app/kaizen /app/kaizen
EXPOSE 8080
ENTRYPOINT ["/app/api"]
