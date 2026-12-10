# operator image; build from the repository root so all modules resolve
FROM golang:1.26 AS build
WORKDIR /src
# one module at the root: the whole tree is the build context
COPY go.mod go.sum ./
COPY api/ api/
COPY operator/ operator/
COPY cli/ cli/
RUN cd operator && CGO_ENABLED=0 go build -o /out/operator ./cmd

FROM alpine:3.21
RUN apk add --no-cache git openssh-client ca-certificates
COPY --from=build /out/operator /usr/local/bin/operator
ENTRYPOINT ["/usr/local/bin/operator"]
