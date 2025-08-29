package api

import (
	"encoding/json"
	"net/http"

	"nuage-go-api/internal/model"

	"github.com/google/uuid"
)

func Health(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("Nuage Go API is Ready"))
}

func PlaceOrder(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	var req model.PlaceOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if len(req.Orders) == 0 {
		http.Error(w, "orders cannot be empty", http.StatusBadRequest)
		return
	}
	for _, o := range req.Orders {
		if o.Quantity <= 0 || (o.Side != model.SideBuy && o.Side != model.SideSell) || o.AccountID == "" || o.SecurityID == "" {
			http.Error(w, "invalid order line", http.StatusBadRequest)
			return
		}
	}

	rid := ""
	if req.RequestID == nil || *req.RequestID == "" {
		u := uuid.NewString()
		rid = u
		req.RequestID = &u
	} else {
		rid = *req.RequestID
	}

	// TODO: integrate real order placement call (HTTP/2 client) here.

	resp := model.PlaceOrderResponse{
		RequestID:     rid,
		Status:        "accepted",
		AcceptedCount: len(req.Orders),
	}

	w.Header().Set("content-type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(&resp)
}
