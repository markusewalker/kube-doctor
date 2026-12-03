FROM gcr.io/distroless/static-debian12:nonroot

ARG TARGETPLATFORM
COPY ${TARGETPLATFORM}/kubedoctor /usr/local/bin/kubedoctor
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/kubedoctor"]
CMD ["serve", "--no-browser", "--address", "0.0.0.0:8080", "--data-dir", "/data"]