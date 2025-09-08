package model

type RequestResponse struct {
	RequestIdentifier string `json:"requestIdentifier"`
	Status            string `json:"status"`
}

type RebalanceRequest struct {
	RequestIdentifier         string                     `json:"requestIdentifier"`
	AccountRebalanceCriterias []AccountRebalanceCriteria `json:"accountRebalanceCriterias"`
}

type AccountRebalanceCriteria struct {
	Attribute string `json:"attribute"`
	Operator  string `json:"operator"`
	Value     string `json:"value"`
}

type RebalanceResponse struct {
	RequestIdentifier string `json:"requestIdentifier"`
	Status            string `json:"status"`
}

type OrdersPlacement struct {
	RequestIdentifier string                   `json:"requestIdentifier"`
	Accounts          []OrdersPlacementAccount `json:"accounts"`
}

type OrdersPlacementAccount struct {
	AccountID    string                 `json:"accountId"`
	RebalanceInd bool                   `json:"rebalance_ind"`
	Orders       []OrdersPlacementOrder `json:"orders"`
}

type OrdersPlacementOrder struct {
	SourceID string `json:"sourceId"`
	Ticker   string `json:"ticker"`
	Side     string `json:"side"` // BUY / SELL
	Qty      int64  `json:"qty"`
}
