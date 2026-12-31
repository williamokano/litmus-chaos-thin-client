package handlers

import (
	"context"
	"os"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

func ListUsers(ctx context.Context, c *litmus.Client, _ Options) (any, error) {
	return c.ListUsers(ctx)
}

func FindUser(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.FindUserByUsername(ctx, o.Username)
}

func GetUser(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.GetUser(ctx, o.UserID)
}

func CreateUser(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return c.CreateUser(ctx, litmus.CreateUserRequest{
		Username: o.Username, Password: os.Getenv(newPassword), Role: litmus.Role(o.Role), Email: o.Email, Name: o.Name,
	})
}

func DeactivateUser(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.DeactivateUser(ctx, o.Username)
}

func ReactivateUser(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.ReactivateUser(ctx, o.Username)
}

func ResetPassword(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.ResetPassword(ctx, o.Username, os.Getenv(newPassword))
}

func UpdatePassword(ctx context.Context, c *litmus.Client, _ Options) (any, error) {
	return nil, c.UpdatePassword(ctx, os.Getenv("LITMUS_CHAOS_PASSWORD"), os.Getenv(newPassword))
}

func UpdateProfile(ctx context.Context, c *litmus.Client, o Options) (any, error) {
	return nil, c.UpdateProfile(ctx, litmus.UpdateProfileRequest{Email: o.Email, Name: o.Name})
}
