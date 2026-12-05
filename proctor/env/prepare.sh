#!/bin/sh
set -eu
docker build -q -t proctor-adopt-t2-desk:dev --label proctor-adopt=t2 proctor/environments
