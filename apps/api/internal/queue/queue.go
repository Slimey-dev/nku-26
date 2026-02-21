package queue

import (
	"context"

	"github.com/jakubdolezal/nku-26/internal/config"
	"github.com/nats-io/nats.go"
)

func New(_ context.Context, cfg config.Config) (*nats.Conn, nats.JetStreamContext, error) {
	nc, err := nats.Connect(cfg.NATSURL)
	if err != nil {
		return nil, nil, err
	}

	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		return nil, nil, err
	}

	_, _ = js.AddStream(&nats.StreamConfig{
		Name:     cfg.NATSStream,
		Subjects: []string{"jobs.analysis.*"},
	})

	return nc, js, nil
}
