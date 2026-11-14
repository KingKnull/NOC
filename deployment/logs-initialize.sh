#!/bin/sh
# Initialize only module-owned volumes. Existing keys are never replaced.
set -eu
umask 077
mkdir -p /var/lib/noc/logs/config /var/lib/noc/logs/journal
mkdir -p /var/lib/victorialogs/config /var/lib/victorialogs/data
for owned_directory in /var/lib/noc/logs /var/lib/noc/logs/config /var/lib/noc/logs/journal /var/lib/victorialogs /var/lib/victorialogs/config /var/lib/victorialogs/data; do
  if [ -L "$owned_directory" ]; then
    echo "Log storage directories must not be symlinks." >&2
    exit 1
  fi
done

publish_secret() {
  source_path=$1
  target_path=$2
  if [ -e "$target_path" ]; then
    if [ -L "$target_path" ] || ! cmp -s "$source_path" "$target_path"; then
      echo "Log configuration differs from retained storage. Use the documented rotation procedure." >&2
      exit 1
    fi
  else
    install -m 0400 -o 10001 -g 10001 "$source_path" "$target_path"
  fi
  chown 10001:10001 "$target_path"
  chmod 0400 "$target_path"
}

publish_secret /run/secrets/logs_password /var/lib/noc/logs/config/log-password
publish_secret /run/secrets/logs_password /var/lib/victorialogs/config/log-password
publish_secret /run/secrets/logs_storage_key /var/lib/noc/logs/config/storage-key

for secret_name in syslog_certificate syslog_private_key syslog_client_ca; do
  if [ -f "/run/secrets/$secret_name" ]; then
    publish_secret "/run/secrets/$secret_name" "/var/lib/noc/logs/config/$secret_name"
  fi
done

for owned_directory in /var/lib/noc/logs /var/lib/noc/logs/config /var/lib/noc/logs/journal /var/lib/victorialogs /var/lib/victorialogs/config /var/lib/victorialogs/data; do
  if [ -L "$owned_directory" ]; then
    echo "Log storage directories must not be symlinks." >&2
    exit 1
  fi
  chown 10001:10001 "$owned_directory"
  chmod 0700 "$owned_directory"
done
