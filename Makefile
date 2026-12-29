minikube-start:
	minikube start --vm-driver=virtualbox --disk-size=30g

docker-build:
	docker buildx build --platform linux/amd64,linux/arm64 -t riyadennis/identity-server:1.4.0 --load .

docker-push:
	docker buildx build --platform linux/amd64,linux/arm64 -t riyadennis/identity-server:1.4.0 --push .

helm-install:
	helm install identity ./zarf/identity

helm-uninstall:
	helm uninstall identity

#helps to fetch service URL to access the pod
minikube-services:
	minikube service list

service-url:
	minikube service identity --url

postgres-install:
	helm install postgres bitnami/postgresql

docker-run:
	docker run -d --rm -e ENV='prod' -e PORT=":8095" -e KEY="this-should-be-secret-shared-only-to-client" \
    -e ISSUER="riya-dennis" -p 8095:8095 --name identity-server --network backend riyadennis/identity-server

docker-run-test:
	docker run -d --rm -e ENV='test' -e PORT=":8095" -e KEY="this-should-be-secret-shared-only-to-client" \
    -e ISSUER="riya-dennis" -p 8088:8088 --name identity-server-test --network backend riyadennis/identity-server

tag:
	git tag -a v2.7.0 -m "fix migrations folder error"
	git push origin v2.7.0

githubToken:
	export GITHUB_TOKEN="your token"

exportEnv:
	export $(xargs < .env)
    GOBIN ?= $$(go env GOPATH)/bin

install-go-test-coverage:
	go install github.com/vladopajic/go-test-coverage/v2@latest

# integration-test runs the godog BDD suite against the GraphQL transport.
# It boots an in-process server backed by a throwaway Postgres container
# (gnomock), so Docker must be running. The suite also runs under `go test ./...`.
integration-test:
	go test ./app/gql/integration/... -v

check-coverage: install-go-test-coverage
	go test ./... -coverprofile=./cover.out -covermode=atomic -coverpkg=$$(go list ./... | grep -v -E '(generated|docs|app/proto$$|app/gql$$|app/mocks|app/gql/graph/model|app/gql/integration)' | tr '\n' ',')
	${GOBIN}/go-test-coverage --config=testcoverage.yaml

docs-fmt:
	swag fmt

docs-generate:
	swag init -g app/main.go

docs-generate-proto:
	protoc --doc_out=docs --doc_opt=html,proto.html app/proto/identity/identity.proto
docker-compose-up:
	docker-compose build --no-cache
	docker-compose up
install-proto:
	brew install protobuf
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
check-proto:
	protoc --version
generate-proto:
	protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative app/proto/identity/identity.proto
