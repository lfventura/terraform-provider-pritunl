.PHONY: build
build:
	go build -gcflags="all=-N -l" -o ~/.terraform.d/plugins/registry.terraform.io/disc/pritunl/0.0.1/darwin_amd64/terraform-provider-pritunl_v0.0.1 main.go

# Pritunl the acceptance tests run against; the CI runs every version of its matrix
PRITUNL_IMAGE ?= ghcr.io/jippi/docker-pritunl:1.32.4469.94
# Whether that version has the server option ovpn_dco ("true" or "false");
# empty lets the tests ask the instance
PRITUNL_OVPN_DCO ?=
# The same for the server option sso_webauth
PRITUNL_SSO_WEBAUTH ?=

.PHONY: test
test:
	@docker rm tf_pritunl_acc_test -f || true
	@docker run --name tf_pritunl_acc_test --hostname pritunl.local --platform linux/amd64 --rm -d --privileged \
		-p 1194:1194/udp \
		-p 1194:1194/tcp \
		-p 80:80/tcp \
		-p 443:443/tcp \
		-p 27017:27017/tcp \
		$(PRITUNL_IMAGE)

	# Wait for MongoDB to be ready inside the container
	@chmod +x ./tools/wait-for-mongo.sh
	./tools/wait-for-mongo.sh tf_pritunl_acc_test 60

	# enables an api access for the pritunl user, updates an api token and secret, restarts Pritunl
	@chmod +x ./tools/enable-api.sh
	./tools/enable-api.sh tf_pritunl_acc_test 60

	# Wait for Pritunl web server
	@chmod +x ./tools/wait-for-it.sh
	./tools/wait-for-it.sh localhost:443 -t 60 -- echo "pritunl web server is up"

	# Wait for API to be ready with credentials
	@chmod +x ./tools/wait-for-api.sh
	./tools/wait-for-api.sh https://localhost/state 180

	# PRITUNL_ACC_CONTAINER lets the server start test inject a slow start in the container;
	# the suite runs close to the 10 minute default of go test, hence -timeout
	TF_ACC=1 \
	PRITUNL_URL="https://localhost/" \
	PRITUNL_INSECURE="true" \
	PRITUNL_TOKEN=tfacctest_token \
	PRITUNL_SECRET=tfacctest_secret \
	PRITUNL_OVPN_DCO="$(PRITUNL_OVPN_DCO)" \
	PRITUNL_SSO_WEBAUTH="$(PRITUNL_SSO_WEBAUTH)" \
	PRITUNL_ACC_CONTAINER=tf_pritunl_acc_test \
	go test -v -cover -count 1 -timeout 20m ./internal/provider

	@docker rm tf_pritunl_acc_test -f
