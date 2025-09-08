package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"nuage-go-api/internal/outbox"
	"nuage-go-api/internal/queue"
)

func HandleRebalanceJob(db *sql.DB, rdb *redis.Client) func(context.Context, queue.Job) error {
	return func(ctx context.Context, j queue.Job) error {
		var p struct{ Criteria []map[string]string `json:"criteria"` }
		if err := json.Unmarshal(j.Payload, &p); err != nil { return err }

		accts, err := resolveAccounts(ctx, db, p.Criteria)
		if err != nil { return fmt.Errorf("resolve: %w", err) }

		snap := j.RequestID
		var accounts []map[string]any

		for _, acct := range accts {
			cash, _ := rdb.Get(ctx, fmt.Sprintf("acc:%s:cash:%s", acct, snap)).Float64()
			syms := rdb.SMembers(ctx, fmt.Sprintf("acc:%s:universe:%s", acct, snap)).Val()

			pipe := rdb.Pipeline()
			cmds := make([]*redis.SliceCmd, 0, len(syms))
			for _, s := range syms {
				cmds = append(cmds, pipe.HMGet(ctx, fmt.Sprintf("sec:%s:%s", s, snap), "price", "raw_score_base"))
			}
			_, _ = pipe.Exec(ctx)

			type cand struct{ sym string; price, base float64 }
			cands := make([]cand, 0, len(syms))
			for i, s := range syms {
				vals, _ := cmds[i].Result()
				price, _ := parseFloat(vals[0])
				base , _ := parseFloat(vals[1])
				if price > 0 && base > 0 {
					cands = append(cands, cand{sym: s, price: price, base: base})
				}
			}

			orders := computeOrders(cash, cands)
			accounts = append(accounts, map[string]any{
				"accountId": acct, "rebalance_ind": true, "orders": orders,
			})
		}

		body := map[string]any{"requestIdentifier": j.RequestID, "accounts": accounts}
		if err := enqueueOutbox(ctx, db, j.RequestID, "/rebalance", body); err != nil { return err }
		outbox.HintChan <- struct{}{}
		return nil
	}
}

func resolveAccounts(ctx context.Context, db *sql.DB, crit []map[string]string) ([]string, error) {
	// TODO: translate crit → WHERE. For now, pick 10 accounts deterministically.
	rows, err := db.QueryContext(ctx, `
	  SELECT accountid FROM staging_customer_demographics ORDER BY accountid LIMIT 10
	`)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil { return nil, err }
		out = append(out, a)
	}
	return out, rows.Err()
}

func computeOrders(cash float64, cands []struct{ sym string; price, base float64 }) []map[string]any {
	if len(cands) == 0 || cash <= 0 { return nil }
	// softmax
	var maxb float64
	for _, c := range cands { if c.base > maxb { maxb = c.base } }
	weights := make([]float64, len(cands))
	var sum float64
	temp := 2.0
	for i, c := range cands {
		w := math.Exp(temp * (c.base - maxb))
		weights[i] = w
		sum += w
	}
	orders := make([]map[string]any, 0, len(cands))
	for i, c := range cands {
		prob := weights[i] / sum
		alloc := cash * prob
		qty := int64(math.Floor(alloc / c.price))
		if qty > 0 {
			orders = append(orders, map[string]any{
				"sourceId": uuid.NewString(),
				"ticker":   c.sym,
				"side":     "BUY",
				"qty":      qty,
			})
		}
	}
	return orders
}

func parseFloat(v any) (float64, error) {
	switch x := v.(type) {
	case string:
		return strconv.ParseFloat(x, 64)
	case []byte:
		return strconv.ParseFloat(string(x), 64)
	case float64:
		return x, nil
	case nil:
		return 0, nil
	default:
		return 0, fmt.Errorf("unexpected type %T", v)
	}
}
