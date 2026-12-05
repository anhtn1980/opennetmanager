# SNMP simulator and test client image (CARD-M1-11). Test only: it is never
# shipped or pushed. Base image pinned by the digest of its multi-arch index.
FROM docker.io/library/python:3.13.18-slim-trixie@sha256:168d3a5d10f2152f8e8d77b6843ac82c22a846cfefeef7afdf9aa630404e82a7

# net-snmp client tools and iproute2 from a Debian snapshot, so the same
# package versions are installed every time. The snapshot's release files are
# older than their validity period, hence Check-Valid-Until.
ARG SNAPSHOT=20261201T000000Z
RUN set -eu; \
	sources=/etc/apt/sources.list.d/debian.sources; \
	sed -i \
		-e "s|http://deb.debian.org/debian-security|http://snapshot.debian.org/archive/debian-security/$SNAPSHOT|" \
		-e "s|http://deb.debian.org/debian|http://snapshot.debian.org/archive/debian/$SNAPSHOT|" \
		"$sources"; \
	if grep -q '^URIs:.*deb\.debian\.org' "$sources"; then exit 1; fi; \
	apt="apt-get -o Acquire::Retries=5 -o Acquire::Check-Valid-Until=false"; \
	$apt update; \
	$apt install -y --no-install-recommends iproute2=6.15.0-1 snmp=5.9.4+dfsg-2+deb13u1; \
	rm -rf /var/lib/apt/lists/*

COPY requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir --disable-pip-version-check --no-deps --only-binary=:all: \
		--require-hashes -r /tmp/requirements.txt \
	&& rm /tmp/requirements.txt \
	&& mkdir /sim /check

COPY entrypoint.sh /usr/local/bin/devsim-entrypoint
ENTRYPOINT ["/bin/sh", "/usr/local/bin/devsim-entrypoint"]
