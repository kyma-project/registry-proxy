package dockerregistry

import (
	"context"

	v1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Namespace is the namespace the docker-registry module installs into by
// default, where it creates the dockerregistry-config pull secret.
const Namespace = "docker-registry"

func GetDockerCredentials(ctx context.Context, k8sclient client.Client, namespace string) (*v1.Secret, error) {
	var secret v1.Secret
	objectKey := client.ObjectKey{
		Name:      "dockerregistry-config",
		Namespace: namespace,
	}

	if err := k8sclient.Get(ctx, objectKey, &secret); err != nil {
		return nil, err
	}

	return &secret, nil
}
