FROM ubuntu:24.04
RUN apt-get update && apt-get install -y --no-install-recommends \
      bash-completion ca-certificates curl git less nano procps python3 \
      redis-server sudo tmux vim && rm -rf /var/lib/apt/lists/*
RUN useradd -m -s /bin/bash student \
 && echo "student ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/student
COPY shop.py /home/student/shop/shop.py
RUN chown -R student:student /home/student && touch /var/log/shop.log
COPY start.sh new-identity.sh /opt/classfork/
RUN chmod +x /opt/classfork/*.sh
CMD ["/opt/classfork/start.sh"]
