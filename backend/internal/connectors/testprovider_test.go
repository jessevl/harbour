// @file testprovider_test.go
// @description A provider double for the framework tests: an in-memory calendar and address book with versions, a delta cursor, 412 on a stale push, an expiring cursor, a down switch, a revoke switch, a listing it can shrink, refusals, a panic and a log of every write it received.
// Used by: the tests of this package.
package connectors

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

type remoteObj struct {
	data    []byte
	version int
	seq     int
	deleted bool
}

type write struct{ Kind, RemoteID string }

type testProvider struct {
	mu        sync.Mutex
	seq       int
	nextID    int
	objs      map[string]*remoteObj // by remote id, per collection "cal1/<id>"
	writes    []write
	revokes   int
	pulls     int
	fullPulls int

	down         bool
	revoked      bool
	expireCursor bool
	fail412      bool

	listed     []Remote         // when set (listOn), what Collections answers instead of the default three
	listOn     bool             // Collections answers listed
	unmappable string           // a push whose text holds this fails the mapping, without a status
	refuse     string           // a push whose text holds this is refused for good (403)
	panicPull  bool             // Pull panics, as a provider bug would
	pullErr    map[string]error // Pull of a remote collection fails with this
}

func newTestProvider() *testProvider { return &testProvider{objs: map[string]*remoteObj{}} }

func (p *testProvider) Name() string { return "caldav" }

func (p *testProvider) Collections(context.Context, *Conn) ([]Remote, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.check(); err != nil {
		return nil, err
	}
	if p.listOn {
		return append([]Remote(nil), p.listed...), nil
	}
	return []Remote{
		{ID: "cal1", Kind: "calendar", Name: "Calendar", Hue: "blue", Primary: true},
		{ID: "cal2", Kind: "calendar", Name: "Birthdays", Primary: false},
		{ID: "book1", Kind: "addressbook", Name: "Contacts", Primary: true},
	}, nil
}

func (p *testProvider) check() error {
	if p.revoked {
		return ErrRevoked
	}
	if p.down {
		return ErrUnreachable
	}
	return nil
}

func key(r Remote, id string) string { return r.ID + "/" + id }

// set puts an object at the provider as an edit made there.
func (p *testProvider) set(coll, id string, data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seq++
	o := p.objs[coll+"/"+id]
	if o == nil {
		o = &remoteObj{}
		p.objs[coll+"/"+id] = o
	}
	o.data, o.version, o.seq, o.deleted = data, o.version+1, p.seq, false
}

func (p *testProvider) remove(coll, id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seq++
	if o := p.objs[coll+"/"+id]; o != nil {
		o.deleted, o.seq = true, p.seq
	}
}

func (p *testProvider) get(coll, id string) *remoteObj {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.objs[coll+"/"+id]
}

func (p *testProvider) writeLog() []write {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]write(nil), p.writes...)
}

func (p *testProvider) Pull(_ context.Context, _ *Conn, r Remote, cursor string) (PullResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.check(); err != nil {
		return PullResult{}, err
	}
	if p.panicPull {
		panic("test provider: pull blew up")
	}
	if err := p.pullErr[r.ID]; err != nil {
		return PullResult{}, err
	}
	p.pulls++
	if p.expireCursor && cursor != "" {
		p.expireCursor = false
		return PullResult{}, ErrCursorExpired
	}
	since := 0
	if cursor != "" {
		since, _ = strconv.Atoi(strings.TrimPrefix(cursor, "v"))
	} else {
		p.fullPulls++
	}
	res := PullResult{Cursor: "v" + strconv.Itoa(p.seq), Full: cursor == "", Status: 200}
	for k, o := range p.objs {
		coll, id, _ := strings.Cut(k, "/")
		if coll != r.ID || o.seq <= since {
			continue
		}
		if o.deleted {
			if cursor != "" {
				res.Changes = append(res.Changes, Change{RemoteID: id, Deleted: true})
			}
			continue
		}
		res.Changes = append(res.Changes, Change{RemoteID: id, Version: strconv.Itoa(o.version), Data: o.data})
	}
	return res, nil
}

func (p *testProvider) Push(_ context.Context, _ *Conn, r Remote, op PushOp) (string, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.check(); err != nil {
		return "", "", err
	}
	if p.fail412 {
		p.fail412 = false
		return "", "", ErrPreconditionRemote
	}
	if p.unmappable != "" && strings.Contains(string(op.Data), p.unmappable) {
		return "", "", Unmappable(errors.New("no mapping"))
	}
	if p.refuse != "" && strings.Contains(string(op.Data), p.refuse) {
		p.writes = append(p.writes, write{Kind: "refused-" + op.Kind, RemoteID: op.RemoteID})
		return "", "", &RefusedError{Status: 403, Reason: "forbiddenForNonOrganizer"}
	}
	p.writes = append(p.writes, write{Kind: op.Kind, RemoteID: op.RemoteID})
	p.seq++
	switch op.Kind {
	case "create":
		p.nextID++
		id := fmt.Sprintf("remote-%d", p.nextID)
		p.writes[len(p.writes)-1].RemoteID = id
		p.objs[key(r, id)] = &remoteObj{data: op.Data, version: 1, seq: p.seq}
		return id, "1", nil
	case "update":
		o := p.objs[key(r, op.RemoteID)]
		if o == nil || strconv.Itoa(o.version) != op.IfVersion {
			return "", "", ErrPreconditionRemote
		}
		o.data, o.version, o.seq = op.Data, o.version+1, p.seq
		return op.RemoteID, strconv.Itoa(o.version), nil
	default:
		o := p.objs[key(r, op.RemoteID)]
		if o == nil || strconv.Itoa(o.version) != op.IfVersion {
			return "", "", ErrPreconditionRemote
		}
		o.deleted, o.seq = true, p.seq
		return op.RemoteID, "", nil
	}
}

func (p *testProvider) Revoke(context.Context, *Conn) (RevokeResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.revokes++
	return ForgetOnly, nil
}
