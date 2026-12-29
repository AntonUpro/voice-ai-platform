FROM alpine:3.21
RUN apk add --no-cache asterisk && test -f /usr/lib/asterisk/modules/app_audiosocket.so
COPY config/ /etc/asterisk/
RUN chmod 755 /etc/asterisk && chmod 644 /etc/asterisk/*.conf
RUN touch /etc/asterisk/ccss.conf /etc/asterisk/udptl.conf /etc/asterisk/pjproject.conf /etc/asterisk/features.conf /etc/asterisk/acl.conf /etc/asterisk/indications.conf
