// @file remote.go
// @description The Remote plug-in: writes to a live-only connector collection go to the provider and are answered only once it has taken them.
// Used by: internal/connectors (live.go registers itself), Put and Delete in put.go.
//
// A live-only collection keeps no rows (computed: "connector", served from memory, calstore.Computed), so there is
// nothing to write in a transaction: the provider is asked first, and the memory mirror is updated only after it
// said yes. A provider that does not answer is ErrRemoteUnavailable and changes nothing.
package calstore

import (
	"context"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// Remote writes objects of a computed collection somewhere else (the provider) instead of failing as read-only.
// The collection is passed so the plug-in knows its connector and remote id; href and the text are as the caller sent them.
type Remote interface {
	Put(ctx context.Context, c *Collection, href string, data []byte, o PutOptions) (*PutResult, error)
	Delete(ctx context.Context, c *Collection, href, ifMatch string) error
}

// RegisterRemote registers the writer of a computed kind ("connector").
func (s *Store) RegisterRemote(kind string, r Remote) {
	s.mu.Lock()
	s.remotes[kind] = r
	s.mu.Unlock()
}

// remoteFor returns the collection and its remote when the collection is computed and a remote is registered for its
// kind. With no remote registered anywhere it costs nothing: no query is made.
func (s *Store) remoteFor(ctx context.Context, collectionID string) (*Collection, Remote, error) {
	s.mu.RLock()
	n := len(s.remotes)
	s.mu.RUnlock()
	if n == 0 {
		return nil, nil, nil
	}
	c, err := loadCollection(s.app, collectionID)
	if err != nil {
		return nil, nil, err
	}
	if c.Source != "computed" || c.Computed == "" {
		return nil, nil, nil
	}
	s.mu.RLock()
	r := s.remotes[c.Computed]
	s.mu.RUnlock()
	return c, r, nil
}

func (s *Store) putRemote(ctx context.Context, collectionID, href string, data []byte, o PutOptions) (*PutResult, bool, error) {
	c, r, err := s.remoteFor(ctx, collectionID)
	if err != nil {
		return nil, true, err
	}
	if r == nil {
		return nil, false, nil
	}
	if len(data) > MaxObjectSize {
		return nil, true, &InvalidError{Precondition: "max-resource-size", Message: "the object is over 1 MiB"}
	}
	res, err := r.Put(ctx, c, href, data, o)
	if err != nil {
		return nil, true, fmt.Errorf("put %s through the provider: %w", href, err)
	}
	return res, true, nil
}

func (s *Store) deleteRemote(ctx context.Context, collectionID, href, ifMatch string) (bool, error) {
	c, r, err := s.remoteFor(ctx, collectionID)
	if err != nil {
		return true, err
	}
	if r == nil {
		return false, nil
	}
	if err := r.Delete(ctx, c, href, ifMatch); err != nil {
		return true, fmt.Errorf("delete %s through the provider: %w", href, err)
	}
	return true, nil
}

// ConnectionPatch re-points a collection at a connector (or away from it): the source, the computed kind, the
// connector and the provider's id. A change of source or computed kind raises the rule epoch so sync tokens issued
// before are refused and phones refetch.
type ConnectionPatch struct {
	Source, Computed, Connector, Remote string
}

// SetConnection applies the patch to a collection.
func (s *Store) SetConnection(ctx context.Context, id string, p ConnectionPatch) error {
	if !sources[p.Source] {
		return &InvalidError{Precondition: "source", Message: "unknown source " + p.Source}
	}
	if _, err := loadCollection(s.app, id); err != nil {
		return err
	}
	if _, err := s.app.DB().NewQuery("UPDATE dav_collections SET source = {:s}, computed = {:c}, connector = {:k}, remote = {:r}, updated = {:now} WHERE id = {:id}").
		Bind(dbx.Params{"s": p.Source, "c": p.Computed, "k": p.Connector, "r": p.Remote, "now": types.NowDateTime().String(), "id": id}).Execute(); err != nil {
		return fmt.Errorf("set connection of %s: %w", id, err)
	}
	return s.BumpRuleEpoch(ctx, id)
}

// EmptyCollection deletes every object of a collection and its tombstones but keeps the collection, its rules and its
// id: a connector turning from copy to live-only forgets the stored copy this way. Sync tokens issued before are refused
// (the purge mark and the rule epoch rise) so phones fetch the collection again.
func (s *Store) EmptyCollection(ctx context.Context, id string) error {
	return s.app.RunInTransaction(func(tx core.App) error {
		if _, err := loadCollection(tx, id); err != nil {
			return err
		}
		for _, q := range []string{
			"DELETE FROM dav_contact_keys WHERE collection = {:id}",
			"DELETE FROM dav_objects WHERE collection = {:id}",
			"DELETE FROM deleted_objects WHERE collection = {:id}", // a live-only calendar keeps no rows to restore into
			"UPDATE dav_collections SET modseq = modseq + 1, purgedModseq = modseq + 1, ruleEpoch = ruleEpoch + 1 WHERE id = {:id}",
		} {
			if _, err := tx.DB().NewQuery(q).Bind(dbx.Params{"id": id}).Execute(); err != nil {
				return fmt.Errorf("empty collection %s: %w", id, err)
			}
		}
		return nil
	})
}
