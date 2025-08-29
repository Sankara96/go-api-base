package model

type Side string

const (
	SideBuy  Side = "buy"
	SideSell Side = "sell"
)

type OrderLine struct {
	AccountID  string  `json:"account_id"`
	SecurityID string  `json:"security_id"`
	Side       Side    `json:"side"`
	Quantity   float64 `json:"quantity"`
}

type PlaceOrderRequest struct {
	RequestID *string     `json:"request_id,omitempty"` // idempotency key; server will mint if missing
	AsOf      *string     `json:"asof,omitempty"`
	Orders    []OrderLine `json:"orders"`
}

type PlaceOrderResponse struct {
	RequestID     string `json:"request_id"`
	Status        string `json:"status"`         // "accepted"
	AcceptedCount int    `json:"accepted_count"` // number of lines accepted
}
type ErrorResponse struct {
	Error string `json:"error"`
}
