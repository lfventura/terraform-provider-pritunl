#!/usr/bin/env bash
# Enable the API access of the default administrator, with the token and the
# secret of tools/mongo.js, and restart Pritunl so that it takes it
#
# MongoDB answers before Pritunl has created that administrator. An update sent
# in between matches no document and succeeds, so it is sent again until it
# matches one.
#
# Pritunl counts the administrators with API access when it starts, and with
# none its web server refuses every request without a session. A count taken
# before the update is only corrected by a periodic check that restarts the web
# server: a minute later, or never when that restart is lost. Restarting the
# container once Pritunl is up makes it start with the right count.

CONTAINER=${1:-tf_pritunl_acc_test}
TIMEOUT=${2:-60}
SCRIPT="$(dirname "$0")/mongo.js"

echo "Enabling the API of the administrator in container '$CONTAINER'..."

elapsed=0
enabled=
while [ $elapsed -lt $TIMEOUT ]; do
    if [ -z "$enabled" ]; then
        output=$(docker exec -i "$CONTAINER" mongo --quiet pritunl < "$SCRIPT" 2>&1)
        case "$output" in
            *'"matchedCount" : 1'*) enabled=1 ;;
        esac
    fi

    # the setup is over once Pritunl logs the start of its own server
    if [ -n "$enabled" ] && docker exec "$CONTAINER" grep -q '\] Starting server$' /var/log/pritunl.log 2>/dev/null; then
        docker restart "$CONTAINER" >/dev/null || exit 1
        echo "The API is enabled and Pritunl restarted after ${elapsed}s"
        exit 0
    fi

    sleep 1
    elapsed=$((elapsed + 1))
done

echo "Timeout: the API is not enabled after ${TIMEOUT}s, last answer: $output"
exit 1
