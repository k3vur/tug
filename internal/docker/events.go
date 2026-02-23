package docker

import (
	"context"
	"time"

	dockerclient "github.com/moby/moby/client"
)

// SubscribeEvents streams container lifecycle events.
func (c *Client) SubscribeEvents(ctx context.Context, ch chan<- DockerEvent) error {
	result := c.api.Events(ctx, dockerclient.EventsListOptions{
		Filters: dockerclient.Filters{}.Add("type", "container"),
	})

	for {
		select {
		case event, ok := <-result.Messages:
			if !ok {
				return nil
			}
			name := event.Actor.Attributes["name"]
			ch <- DockerEvent{
				Action:      string(event.Action),
				ContainerID: event.Actor.ID,
				Name:        name,
				Timestamp:   time.Unix(event.Time, event.TimeNano),
			}
		case err := <-result.Err:
			if ctx.Err() != nil {
				return nil
			}
			return err
		case <-ctx.Done():
			return nil
		}
	}
}
