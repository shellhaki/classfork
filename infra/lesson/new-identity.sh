#!/bin/bash
set -e
rm -f /etc/machine-id /etc/ssh/ssh_host_*
tr -d - < /proc/sys/kernel/random/uuid > /etc/machine-id
if command -v ssh-keygen >/dev/null; then ssh-keygen -A >/dev/null; fi
