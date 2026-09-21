#!/bin/sh
# Prepares the throwaway cluster: the BareMetalHost definition, the machines, and a
# kubeconfig the other containers can use.
#
# The Metal³ operator is deliberately not installed. The provisioning receiver patches a
# BareMetalHost object, and Metal³ is what would then read that object and contact the
# machine. With no operator running, the patch stays as written and the tests read it back,
# so the tests check the instruction that would have been sent to the hardware.
set -eu

KUBECONFIG_FROM_SERVER=/output/kubeconfig.yaml
KUBECONFIG_FOR_CONTAINERS=/output/kubeconfig-internal.yaml

echo "waiting for the cluster to answer…"
attempt=0
while [ ! -s "$KUBECONFIG_FROM_SERVER" ]; do
    attempt=$((attempt + 1))
    [ "$attempt" -lt 120 ] || { echo "k3s never wrote $KUBECONFIG_FROM_SERVER" >&2; exit 1; }
    sleep 1
done

# k3s writes its own address as 127.0.0.1, which is true for k3s and false for every other
# container. The service name works everywhere, and k3s was started with --tls-san for it
# so the certificate covers it too.
sed 's|https://127.0.0.1:6443|https://kubernetes:6443|' "$KUBECONFIG_FROM_SERVER" > "$KUBECONFIG_FOR_CONTAINERS"
export KUBECONFIG="$KUBECONFIG_FOR_CONTAINERS"

attempt=0
until kubectl get --raw /readyz > /dev/null 2>&1; do
    attempt=$((attempt + 1))
    [ "$attempt" -lt 120 ] || { echo "the cluster never became ready" >&2; exit 1; }
    sleep 1
done

echo "installing the BareMetalHost definition…"
kubectl apply -f /fixtures/baremetalhosts-crd.yaml
kubectl wait --for=condition=Established --timeout=60s crd/baremetalhosts.metal3.io

echo "registering the lab's machines…"
kubectl apply -f /fixtures/hosts.generated.yaml

echo
kubectl get baremetalhosts --all-namespaces --no-headers | wc -l | tr -d ' ' | xargs printf '%s machines registered, no operator running\n'
