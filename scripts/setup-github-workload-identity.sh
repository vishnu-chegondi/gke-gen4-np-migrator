#!/usr/bin/env bash
set -euo pipefail

usage() {
  echo "Usage: $0 PROJECT_ID OWNER/REPOSITORY [POOL_ID] [PROVIDER_ID] [SERVICE_ACCOUNT_NAME]" >&2
  exit 2
}

[[ $# -ge 2 && $# -le 5 ]] || usage

PROJECT_ID=$1
REPOSITORY=$2
POOL_ID=${3:-github}
PROVIDER_ID=${4:-github}
SERVICE_ACCOUNT_NAME=${5:-gen4-migrator}

if ! command -v gcloud >/dev/null 2>&1; then
  echo "Error: gcloud CLI is required" >&2
  exit 1
fi

PROJECT_NUMBER=$(gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)')
if [[ -z "$PROJECT_NUMBER" ]]; then
  echo "Error: could not determine project number for $PROJECT_ID" >&2
  exit 1
fi

gcloud services enable \
  iam.googleapis.com \
  iamcredentials.googleapis.com \
  sts.googleapis.com \
  --project="$PROJECT_ID"

gcloud iam workload-identity-pools create "$POOL_ID" \
  --project="$PROJECT_ID" \
  --location=global \
  --display-name="GitHub Actions"

gcloud iam workload-identity-pools providers create-oidc "$PROVIDER_ID" \
  --project="$PROJECT_ID" \
  --location=global \
  --workload-identity-pool="$POOL_ID" \
  --issuer-uri="https://token.actions.githubusercontent.com" \
  --attribute-mapping="google.subject=assertion.sub,attribute.repository=assertion.repository" \
  --attribute-condition="assertion.repository == '${REPOSITORY}'"

gcloud iam service-accounts create "$SERVICE_ACCOUNT_NAME" \
  --project="$PROJECT_ID"

SERVICE_ACCOUNT="${SERVICE_ACCOUNT_NAME}@${PROJECT_ID}.iam.gserviceaccount.com"
gcloud iam service-accounts add-iam-policy-binding "$SERVICE_ACCOUNT" \
  --project="$PROJECT_ID" \
  --role="roles/iam.workloadIdentityUser" \
  --member="principalSet://iam.googleapis.com/projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/${POOL_ID}/attribute.repository/${REPOSITORY}"

echo
echo "Add these GitHub Actions repository secrets:"
echo "GCP_WORKLOAD_IDENTITY_PROVIDER=projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/${POOL_ID}/providers/${PROVIDER_ID}"
echo "GCP_SERVICE_ACCOUNT=${SERVICE_ACCOUNT}"
echo
echo "Grant this service account the least-privilege roles required by your Terraform resources and GCS state bucket."
