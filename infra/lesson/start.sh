#!/bin/bash
# The machine stops when this script ends, so it never does.
redis-server --bind 127.0.0.1 --save "" --appendonly no --daemonize yes
while true; do
  su student -c "python3 /home/student/shop/shop.py" >> /var/log/shop.log 2>&1
  sleep 1
done
