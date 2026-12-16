#!/bin/sh
# Builds the API image and pushes it to ECR; ECS service demo-api runs it.
set -eu
REPO=111122223333.dkr.ecr.ap-northeast-2.amazonaws.com/demo-api
docker build -t "$REPO:$1" .
docker push "$REPO:$1"
