package container

import (
	"context"

	tripv1 "github.com/naastyurasova21/template/internal/generated/trip/v1"
	grpccreate "github.com/naastyurasova21/template/internal/grpc/trip/create"
	grpcfinish "github.com/naastyurasova21/template/internal/grpc/trip/finish"
	grpcget "github.com/naastyurasova21/template/internal/grpc/trip/get"
	grpcpositioncreate "github.com/naastyurasova21/template/internal/grpc/trip/position/create"
	grpcpositionlist "github.com/naastyurasova21/template/internal/grpc/trip/position/list"
)

type grpcServerImpl struct {
	tripv1.UnimplementedTripServiceServer

	create         *grpccreate.Handler
	get            *grpcget.Handler
	finish         *grpcfinish.Handler
	positionCreate *grpcpositioncreate.Handler
	positionList   *grpcpositionlist.Handler
}

var _ tripv1.TripServiceServer = (*grpcServerImpl)(nil)

func (s *grpcServerImpl) CreateTrip(
	ctx context.Context,
	req *tripv1.CreateTripRequest,
) (*tripv1.Trip, error) {
	return s.create.CreateTrip(ctx, req)
}

func (s *grpcServerImpl) GetTrip(
	ctx context.Context,
	req *tripv1.GetTripRequest,
) (*tripv1.Trip, error) {
	return s.get.GetTrip(ctx, req)
}

func (s *grpcServerImpl) FinishTrip(
	ctx context.Context,
	req *tripv1.FinishTripRequest,
) (*tripv1.Trip, error) {
	return s.finish.FinishTrip(ctx, req)
}

func (s *grpcServerImpl) AddPosition(
	ctx context.Context,
	req *tripv1.AddPositionRequest,
) (*tripv1.Position, error) {
	return s.positionCreate.AddPosition(ctx, req)
}

func (s *grpcServerImpl) ListPositions(
	ctx context.Context,
	req *tripv1.ListPositionsRequest,
) (*tripv1.ListPositionsResponse, error) {
	return s.positionList.ListPositions(ctx, req)
}
