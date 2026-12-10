//go:generate go tool mockgen -source=grpc_contract.go -destination=grpc_mocks_test.go -package=push

package push

import (
	"context"

	"google.golang.org/grpc"

	pushv1 "github.com/naastyurasova21/template/internal/generated/push/v1"
)

type pushRPC interface {
	SendPush(
		ctx context.Context,
		in *pushv1.SendPushRequest,
		opts ...grpc.CallOption,
	) (*pushv1.SendPushResponse, error)
}
