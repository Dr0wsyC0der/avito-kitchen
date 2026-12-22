FROM golang:1.27.3-alpine AS build
WORKDIR /src
COPY go.* ./
RUN go mod download
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -o /bin/api ./cmd/api

FROM alpine:3.22.2
COPY --from=build /bin/api /usr/local/bin/
USER 65532:65532
CMD ["api"]
