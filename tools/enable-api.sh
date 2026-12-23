#!/usr/bin/env bash
# Enable the API access of the default administrator, with the token and the
# secret of tools/mongo.js
#
# MongoDB answers before Pritunl has created that administrator. An update sent
# in between matches no document and succeeds, and the API then never accepts
# the credentials, so the update is sent again until it matches one.

CONTAINER=${1:-tf_pritunl_acc_test}
TIMEOUT=${2:-60}
SCRIPT="$(dirname "$0")/mongo.js"

echo "Enabling the API of the administrator in container '$CONTAINER'..."

elapsed=0
while [ $elapsed -lt $TIMEOUT ]; do
    output=$(docker exec -i "$CONTAINER" mongo --quiet pritunl < "$SCRIPT" 2>&1)
    case "$output" in
        *'"matchedCount" : 1'*)
            echo "The API is enabled after ${elapsed}s"
            exit 0
            ;;
    esac
    sleep 1
    elapsed=$((elapsed + 1))
done

echo "Timeout: no administrator to enable the API for after ${TIMEOUT}s, last answer: $output"
exit 1
