package workflow

import (
	"github.com/jakubdolezal/nku-26/internal/config"
	"go.temporal.io/sdk/client"
)

func NewClient(cfg config.Config) (client.Client, error) {
	return client.Dial(client.Options{
		HostPort:  cfg.TemporalAddress,
		Namespace: cfg.TemporalNamespace,
	})
}
