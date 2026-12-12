package ports

import (
	"context"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

// RouterGateway is the outbound port for reading and mutating a router's state.
type RouterGateway interface {
	Login(ctx context.Context, password string) error
	Logout(ctx context.Context)
	ReadState(ctx context.Context) (*router.State, error)
	ApplyChange(ctx context.Context, change router.Change) error
}
