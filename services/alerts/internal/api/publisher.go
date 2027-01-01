package api

import (
	"encoding/json"

	"github.com/nats-io/nats.go"

	"warden/services/alerts/internal/database"
	"warden/services/alerts/internal/worker"
)

func publishAlertCreated(nc *nats.Conn, a database.Alert) error {
	evt := worker.AlertCreatedEvent{
		AlertID:  a.ID,
		UserID:   a.UserID,
		Exchange: a.Exchange,
		Market:   a.Market,
		Symbol:   a.Symbol,
		Price:    a.Price,
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return nc.Publish(worker.SubjectAlertCreated, data)
}

func publishAlertUpdated(nc *nats.Conn, a database.Alert) error {
	evt := worker.AlertUpdatedEvent{
		AlertID:  a.ID,
		UserID:   a.UserID,
		Exchange: a.Exchange,
		Market:   a.Market,
		Symbol:   a.Symbol,
		Price:    a.Price,
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return nc.Publish(worker.SubjectAlertUpdated, data)
}

func publishAlertDeleted(nc *nats.Conn, a database.Alert) error {
	evt := worker.AlertDeletedEvent{
		AlertID:  a.ID,
		Exchange: a.Exchange,
		Market:   a.Market,
		Symbol:   a.Symbol,
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return nc.Publish(worker.SubjectAlertDeleted, data)
}
