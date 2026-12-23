#!/usr/bin/env bash
# Run only against the disposable MySQL service container created by CI.
set -euo pipefail
: "${MYSQL_CONTAINER:?Missing CI service container}" "${MYSQL_PORT:?Missing CI port}"
password=$(openssl rand -hex 24)
echo "::add-mask::$password"
mysql_ci() {
  docker exec -i "$MYSQL_CONTAINER" sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -uroot'
}

# Restrict the fixture account to test databases, including dynamically
# allocated databases for AI, documents and expiry reminders.
mysql_ci <<SQL
CREATE USER 'launch_test'@'%' IDENTIFIED BY '$password';
GRANT ALL ON \`launch\_test\_%\`.* TO 'launch_test'@'%';
SQL

prefix="launch_test_${GITHUB_RUN_ID:?}"
dsn="launch_test:$password@tcp(127.0.0.1:$MYSQL_PORT)"
create_fixture() {
  local name="$1" db="$2"
  echo "CREATE DATABASE $db CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;" | mysql_ci
  export "$name=$dsn/$db"
}

create_fixture LAUNCH_TEST_DATABASE_DSN "$prefix"
for key in APP RESTORE BOOTSTRAP PROVIDER ACCOUNT_STORE LOGOUT EXTERNAL BRIDGE MAPPING HTTP; do
  create_fixture "LAUNCH_TEST_${key}_DATABASE_DSN" "${prefix}_${key,,}"
done
create_fixture LAUNCH_TEST_EXPIRY_DSN "launch_test_expiry_${GITHUB_RUN_ID}"
export LAUNCH_AI_TEST_BASE_DSN="$LAUNCH_TEST_DATABASE_DSN"
export LAUNCH_DOCUMENT_TEST_BASE_DSN="$LAUNCH_TEST_DATABASE_DSN"

log=$(mktemp)
go test -race -count=1 -json ./... >"$log" || {
  jq -r 'select(.Action == "fail" or (.Output // "" | test("[.]go:[0-9]+:|WARNING: DATA RACE|panic:"))) | .Output // .Test // .Package' "$log"
  exit 1
}
for test in TestAIStorefrontChanges TestRecoveryAndPaymentQueue TestProductUploadRoundTrip TestApplicationFlows TestPurchaseSnapshotBridge TestAIAdminWorkflow TestDocumentManagementHTTPAndSEO TestExpiryRemindersDatabase TestExpiryReminderHTTPPermissionsAndQuotaContract TestQueuedCredentialMail; do
  jq -es --arg name "$test" 'any(.[]; .Action == "pass" and .Test == $name)' "$log" >/dev/null || {
    echo "::error::Required integration test did not pass: $test"
    exit 1
  }
  echo "PASS $test"
done
