FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY *.html ./
COPY static ./static
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /kalender . && mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /kalender /kalender
# A named volume mounted here inherits this ownership, so the nonroot user can write the database.
COPY --from=build --chown=nonroot:nonroot /data /data
ENV DATA_DIR=/data
EXPOSE 8080
ENTRYPOINT ["/kalender"]
