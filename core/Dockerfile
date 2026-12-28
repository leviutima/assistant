FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /assistant ./cmd/assistant

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /assistant /assistant
COPY update /update
ENV ASSISTANT_UPDATE_DIR=/update
EXPOSE 9200
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --start-interval=2s --retries=3 CMD ["/assistant", "health"]
ENTRYPOINT ["/assistant"]
