#!/bin/sh
set -e

# Offer updates at install (docs/adr/0012-in-place-update.md). The question is
# asked once and defaults to off; a noninteractive install takes that default,
# and an unattended one can preseed the answer with debconf-set-selections.
. /usr/share/debconf/confmodule

db_input high niac/automatic-updates || true
db_go || true
