IMAGE   ?= ghcr.io/guiguan/tesla-sungrow-charge-controller:latest
SOURCE  ?= https://github.com/guiguan/tesla-sungrow-charge-controller
BIN      = tesla-sungrow-charge-controller

.DEFAULT_GOAL := help
.PHONY: help build run test tidy image publish deploy undeploy

help:              ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
	  awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

build:             ## Build the local binary into ./build
	go build -o build/$(BIN) .

run:               ## Run locally with env from the current shell
	go run .

test:              ## Run tests
	go test ./...

tidy:              ## go mod tidy
	go mod tidy

image:             ## Build the image and open an interactive shell in it (inspect)
	dagger call build --src . \
	  with-label --name org.opencontainers.image.source --value $(SOURCE) \
	  terminal --cmd bash

publish:           ## Build and publish the image to $(IMAGE)
	dagger call build --src . \
	  with-label --name org.opencontainers.image.source --value $(SOURCE) \
	  publish --address $(IMAGE)

deploy:            ## Apply k8s manifests (requires k8s/secret.yaml)
	kubectl apply -f k8s/namespace.yaml -f k8s/secret.yaml -f k8s/deployment.yaml

undeploy:          ## Delete the namespace (removes all resources)
	kubectl delete namespace tesla-sungrow-charge-controller
