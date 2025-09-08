package api

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"nuage-go-api/internal/model"
)

// processUploadAsync simulates async parsing + callback
func processUploadAsync(reqID, filePath string) {
	log.Printf("processing upload %s at %s", reqID, filePath)
	// TODO: parse ZIP, load CSV into Postgres/Redis
	time.Sleep(3 * time.Second) // simulate work

	// callback to evaluator
	cb := model.RequestResponse{
		RequestIdentifier: reqID,
		Status:            "FILE_PROCESSED",
	}
	postCallback("/fileack", cb)
}

func processRebalanceAsync(req model.RebalanceRequest) {
	log.Printf("processing rebalance %s", req.RequestIdentifier)
	// TODO: compute SELL->cash, then BUY probabilities
	time.Sleep(3 * time.Second) // simulate compute

	// assemble fake order placement payload
	orders := model.OrdersPlacement{
		RequestIdentifier: req.RequestIdentifier,
		Accounts: []model.OrdersPlacementAccount{
			{
				AccountID:    "acct-1",
				RebalanceInd: true,
				Orders: []model.OrdersPlacementOrder{
					{SourceID: "o1", Ticker: "AAPL", Side: "BUY", Qty: 10},
				},
			},
		},
	}
	postCallback("/rebalance", orders)
}

func postCallback(path string, body interface{}) {
	base := os.Getenv("EVALUATOR_BASE_URL")
	if base == "" {
		log.Printf("EVALUATOR_BASE_URL not set, skipping callback %s", path)
		return
	}
	b, _ := json.Marshal(body)
	url := base + path
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		log.Printf("callback %s failed: %v", url, err)
		return
	}
	defer resp.Body.Close()
	log.Printf("callback %s -> %d", url, resp.StatusCode)
}
