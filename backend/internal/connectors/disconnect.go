// @file disconnect.go
// @description Disconnect: ends the grant at the provider where that is possible, optionally keeps the copies as local collections, ends the connector's mail account and removes the connector with its tokens, items, cursors and history.
// Used by: routes.go (DELETE /api/connectors/{id}), move.go (a connector with nothing left).
//
// Disconnect is always available, whatever the state: a provider that cannot be reached or a token that cannot be opened
// only means the grant is forgotten here (data.revoke "forget-only").
package connectors

import (
	"context"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/realtime"
)

// Disconnect removes a connector. With keep, the copies stay as local collections (as after a move) and only the link
// to the provider ends; a live-only collection has no copy and goes.
func (r *Registry) Disconnect(ctx context.Context, id string, keep bool) (RevokeResult, error) {
	unlock := r.lock(id)
	defer unlock()
	rec, err := r.load(id)
	if err != nil {
		return "", err
	}
	result := ForgetOnly
	if conn, p, err := r.openConn(rec); err == nil {
		if res, err := p.Revoke(ctx, conn); err == nil && res != "" {
			result = res
		}
	}
	r.mu.Lock()
	mail := r.mail
	r.mu.Unlock()
	if mail != nil {
		var ids []string
		_ = r.app.DB().NewQuery("SELECT id FROM mail_accounts WHERE connector = {:c}").Bind(dbx.Params{"c": id}).Column(&ids)
		for _, aid := range ids {
			if err := mail.Disconnect(ctx, aid); err != nil {
				return "", err
			}
		}
	}
	colls, err := r.collections(id)
	if err != nil {
		return "", err
	}
	live := rec.GetString("copyMode") == "live"
	for _, c := range colls {
		if keep && !live && !isMovedMarker(c.Remote) {
			if err := r.store.SetConnection(ctx, c.ID, calstore.ConnectionPatch{Source: "local"}); err != nil {
				return "", err
			}
			r.forget(c.ID)
			continue
		}
		if isMovedMarker(c.Remote) {
			continue
		}
		if err := r.dropCollection(ctx, c.ID); err != nil {
			return "", err
		}
	}
	rec.Set("state", "disconnected")
	r.publishGone(rec)
	return result, r.removeConnector(ctx, rec)
}

func isMovedMarker(remote string) bool { return len(remote) > 6 && remote[:6] == "moved:" }

// publishGone tells open screens a connector went (state `disconnected`, the only time a client sees it).
func (r *Registry) publishGone(rec *core.Record) {
	owner := rec.GetString("user")
	realtime.Publish(r.app, TopicConnectors, func(viewer *core.Record) (any, bool) {
		return map[string]any{"id": rec.Id, "state": "disconnected", "stateWords": ""}, viewer.GetString("role") == "adult" || viewer.Id == owner
	})
	r.PublishSources(owner)
}

// removeConnector deletes the row and what hangs off it.
func (r *Registry) removeConnector(ctx context.Context, rec *core.Record) error {
	for _, q := range []string{
		"DELETE FROM connector_log WHERE connector = {:c}",
		"DELETE FROM connector_items WHERE connector = {:c}",
		"DELETE FROM connector_cursors WHERE connector = {:c}",
	} {
		if _, err := r.app.DB().NewQuery(q).Bind(dbx.Params{"c": rec.Id}).Execute(); err != nil {
			return err
		}
	}
	r.mu.Lock()
	delete(r.runs, rec.Id)
	delete(r.moving, rec.Id)
	r.mu.Unlock()
	_, _ = r.app.DB().NewQuery("DELETE FROM jobs WHERE type = {:t} AND target = {:c} AND state = 'pending'").Bind(dbx.Params{"t": JobSync, "c": rec.Id}).Execute()
	if err := r.app.Delete(rec); err != nil {
		return err
	}
	r.PublishSources(rec.GetString("user"))
	return nil
}
