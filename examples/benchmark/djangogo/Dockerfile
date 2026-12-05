# bench.py builds bin/bench on the host: CGO_ENABLED=0 go build -trimpath -ldflags="-s -w".
FROM gcr.io/distroless/static-debian12:nonroot
COPY bin/bench /bench
EXPOSE 8000
ENTRYPOINT ["/bench"]
CMD ["serve", "--addr", ":8000"]
