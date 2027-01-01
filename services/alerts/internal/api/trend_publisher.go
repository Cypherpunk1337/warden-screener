package api

import (
	"encoding/json"

	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/database"
	"warden/services/alerts/internal/worker"
)

func publishTrendCreated(nc *nats.Conn, a database.TrendAlert) error {
	evt := worker.TrendUpsertEvent{
		AlertID:   a.ID,
		UserID:    a.UserID,
		Exchange:  a.Exchange,
		Market:    a.Market,
		Symbol:    a.Symbol,
		T1:        a.T1,
		P1:        a.P1,
		T2:        a.T2,
		P2:        a.P2,
		Direction: a.Direction,
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return nc.Publish(worker.SubjectTrendCreated, data)
}

func publishTrendUpdated(nc *nats.Conn, a database.TrendAlert) error {
	evt := worker.TrendUpsertEvent{
		AlertID:   a.ID,
		UserID:    a.UserID,
		Exchange:  a.Exchange,
		Market:    a.Market,
		Symbol:    a.Symbol,
		T1:        a.T1,
		P1:        a.P1,
		T2:        a.T2,
		P2:        a.P2,
		Direction: a.Direction,
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return nc.Publish(worker.SubjectTrendUpdated, data)
}

func publishTrendDeleted(nc *nats.Conn, a database.TrendAlert) error {
	evt := worker.TrendDeletedEvent{
		AlertID:  a.ID,
		Exchange: a.Exchange,
		Market:   a.Market,
		Symbol:   a.Symbol,
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return nc.Publish(worker.SubjectTrendDeleted, data)
}
