package domainerror

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type internalError struct {
	cause error
}

func (e *internalError) Error() string {
	return "Internal server error"
}

func (e *internalError) Unwrap() error {
	return e.cause
}

func (e *internalError) GRPCStatus() *status.Status {
	return status.New(codes.Internal, e.Error())
}
