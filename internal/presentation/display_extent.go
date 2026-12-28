package presentation

import "bonasusx5/internal/async"

type ExtentRequest struct {
	Serial        uint64
	Width, Height int
}
type ExtentResult struct {
	Request ExtentRequest
	Err     error
}
type ExtentExchange struct {
	Requests *async.Inbox[ExtentRequest]
	Results  *async.Inbox[ExtentResult]
}

func NewExtentExchange() *ExtentExchange {
	return &ExtentExchange{Requests: async.NewInbox[ExtentRequest](), Results: async.NewInbox[ExtentResult]()}
}
