#!/bin/sh
# Starts SeaweedFS in one-server mode with the S3 protocol. The access keys come from the environment,
# so no credential is written into the repository.
set -e
cat > /tmp/s3.json <<EOF
{
  "identities": [
    {
      "name": "aid-server",
      "credentials": [{ "accessKey": "${AID_S3_ACCESS_KEY}", "secretKey": "${AID_S3_SECRET_KEY}" }],
      "actions": ["Admin", "Read", "Write", "List", "Tagging"]
    }
  ]
}
EOF
exec weed server -dir=/data -s3 -s3.port=8333 -s3.config=/tmp/s3.json -master.volumeSizeLimitMB=1024 -volume.max=0
