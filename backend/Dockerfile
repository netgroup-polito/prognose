FROM golang:1.26-alpine AS build
WORKDIR /source
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /prognose-backend ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /prognose-backend /prognose-backend
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/prognose-backend"]
