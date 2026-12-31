package handlers

import (
	"context"
	"os"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func CreateToken(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.CreateAPIToken(ctx, o.Name, o.Days)
}

func ListTokens(ctx context.Context, c *litmus.Client, _ Options) (any, error) {
	return c.ListAPITokens(ctx)
}

func DeleteToken(ctx context.Context, c *litmus.Client, _ Options) (any, error) {
	return nil, c.DeleteAPIToken(ctx, os.Getenv("LITMUS_CHAOS_OLD_TOKEN"))
}

func Logout(ctx context.Context, c *litmus.Client, _ Options) (any, error) {
	return nil, c.Logout(ctx)
}
