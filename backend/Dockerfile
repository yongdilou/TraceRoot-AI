FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/traceroot-api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/traceroot-api /traceroot-api
EXPOSE 8080
ENTRYPOINT ["/traceroot-api"]
