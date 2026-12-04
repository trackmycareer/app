package packet

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/trackmycareer/app/pkg/types"
)

// fakeRepo is an in-memory stand-in for the pgx repository, following the
// hand-written fake pattern used elsewhere in this codebase. Sources are keyed
// by owner so cross-user scoping behaves like the real queries.
type fakeRepo struct {
	users   map[uuid.UUID]string
	tags    map[uuid.UUID]ownedTag
	jobs    map[uuid.UUID]ownedJob
	wins    map[uuid.UUID]ownedWin
	certs   map[uuid.UUID]ownedCert
	skills  map[uuid.UUID]ownedSkill
	packets map[uuid.UUID]Packet
	items   map[uuid.UUID][]Item
	links   map[uuid.UUID]*fakeLink
	opens   int
}

type ownedTag struct {
	owner uuid.UUID
	name  string
}

type ownedJob struct {
	owner          uuid.UUID
	title, company string
}

type ownedWin struct {
	owner uuid.UUID
	win   WinContent
	jobID *uuid.UUID
}

type ownedCert struct {
	owner uuid.UUID
	cert  CertContent
}

type ownedSkill struct {
	owner uuid.UUID
	skill SkillContent
}

type fakeLink struct {
	Link
	hash []byte
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		users:   map[uuid.UUID]string{},
		tags:    map[uuid.UUID]ownedTag{},
		jobs:    map[uuid.UUID]ownedJob{},
		wins:    map[uuid.UUID]ownedWin{},
		certs:   map[uuid.UUID]ownedCert{},
		skills:  map[uuid.UUID]ownedSkill{},
		packets: map[uuid.UUID]Packet{},
		items:   map[uuid.UUID][]Item{},
		links:   map[uuid.UUID]*fakeLink{},
	}
}

// roundTrip mimics JSONB storage so the fake never shares pointers with the
// caller and only allow-listed fields survive.
func roundTrip[T any](v T) T {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}

// ownedRole returns the label of one of userID's roles.
func (f *fakeRepo) ownedRole(userID uuid.UUID, id *uuid.UUID) (string, bool) {
	if id == nil {
		return "", false
	}
	j, ok := f.jobs[*id]
	if !ok || j.owner != userID {
		return "", false
	}
	return j.title + ", " + j.company, true
}

// deleteJob mimics ON DELETE SET NULL on wins and packets.
func (f *fakeRepo) deleteJob(id uuid.UUID) {
	delete(f.jobs, id)
	for wid, w := range f.wins {
		if w.jobID != nil && *w.jobID == id {
			w.jobID = nil
			f.wins[wid] = w
		}
	}
	for pid, p := range f.packets {
		if p.RoleJobID != nil && *p.RoleJobID == id {
			p.RoleJobID = nil
			f.packets[pid] = p
		}
	}
}

// read returns the stored packet with the live role label, as packetColumns
// does. The stored RoleLabel is the snapshot.
func (f *fakeRepo) read(p Packet) Packet {
	if label, ok := f.ownedRole(p.UserID, p.RoleJobID); ok {
		p.RoleLabel = &label
	}
	return p
}

func (f *fakeRepo) ListPackets(_ context.Context, userID uuid.UUID) ([]Packet, error) {
	var out []Packet
	for _, p := range f.packets {
		if p.UserID == userID {
			out = append(out, f.read(p))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (f *fakeRepo) GetPacket(_ context.Context, userID, id uuid.UUID) (Packet, error) {
	p, ok := f.packets[id]
	if !ok || p.UserID != userID {
		return Packet{}, ErrNotFound
	}
	var kept []uuid.UUID
	for _, t := range p.TagSectionIDs {
		if tg, ok := f.tags[t]; ok && tg.owner == userID {
			kept = append(kept, t)
		}
	}
	p.TagSectionIDs = kept
	return f.read(p), nil
}

func (f *fakeRepo) PacketExists(ctx context.Context, userID, id uuid.UUID) (bool, error) {
	_, err := f.GetPacket(ctx, userID, id)
	return err == nil, nil
}

func (f *fakeRepo) CountPackets(_ context.Context, userID uuid.UUID) (int, error) {
	n := 0
	for _, p := range f.packets {
		if p.UserID == userID {
			n++
		}
	}
	return n, nil
}

func (f *fakeRepo) ListItems(_ context.Context, userID uuid.UUID, packetIDs []uuid.UUID) (map[uuid.UUID][]Item, error) {
	out := map[uuid.UUID][]Item{}
	for _, id := range packetIDs {
		if p, ok := f.packets[id]; ok && p.UserID == userID {
			out[id] = roundTrip(f.items[id])
		}
	}
	return out, nil
}

func (f *fakeRepo) AddedWinCounts(_ context.Context, userID uuid.UUID, packetIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	for _, id := range packetIDs {
		p, ok := f.packets[id]
		if !ok || p.UserID != userID {
			continue
		}
		stored := map[uuid.UUID]bool{}
		for _, it := range f.items[id] {
			if it.SourceType == TypeWin {
				stored[it.SourceID] = true
			}
		}
		for wid, w := range f.wins {
			d := w.win.OccurredOn.Time
			if p.RoleLabel != nil && (p.RoleJobID == nil || w.jobID == nil || *w.jobID != *p.RoleJobID) {
				continue
			}
			if w.owner == userID && !stored[wid] && !d.Before(p.PeriodStart.Time) && !d.After(p.PeriodEnd.Time) {
				out[id]++
			}
		}
	}
	return out, nil
}

func (f *fakeRepo) LinkStats(_ context.Context, userID uuid.UUID, _ []uuid.UUID, now time.Time) (map[uuid.UUID]linkStats, error) {
	out := map[uuid.UUID]linkStats{}
	for _, l := range f.links {
		if l.UserID != userID {
			continue
		}
		st := out[l.PacketID]
		switch linkStatus(l.Link, now) {
		case LinkActive:
			st.Counts.Active++
			if l.OpenCount > 0 {
				st.AnyActiveOpened = true
			}
		case LinkExpired:
			st.Counts.Expired++
		case LinkRevoked:
			st.Counts.Revoked++
		}
		out[l.PacketID] = st
	}
	return out, nil
}

func (f *fakeRepo) CurrentSources(_ context.Context, userID uuid.UUID, winIDs, certIDs, skillIDs []uuid.UUID) (CurrentSources, error) {
	cur := CurrentSources{
		Wins: map[uuid.UUID]WinContent{}, Certs: map[uuid.UUID]CertContent{},
		Skills: map[uuid.UUID]SkillContent{}, WinRoles: map[uuid.UUID]uuid.UUID{},
	}
	for _, id := range winIDs {
		if w, ok := f.wins[id]; ok && w.owner == userID {
			cur.Wins[id] = roundTrip(w.win)
			if w.jobID != nil {
				cur.WinRoles[id] = *w.jobID
			}
		}
	}
	for _, id := range certIDs {
		if c, ok := f.certs[id]; ok && c.owner == userID {
			cur.Certs[id] = roundTrip(c.cert)
		}
	}
	for _, id := range skillIDs {
		if s, ok := f.skills[id]; ok && s.owner == userID {
			cur.Skills[id] = roundTrip(s.skill)
		}
	}
	return cur, nil
}

func (f *fakeRepo) TagNames(_ context.Context, userID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if t, ok := f.tags[id]; ok && t.owner == userID {
			out[id] = t.name
		}
	}
	return out, nil
}

func (f *fakeRepo) UserName(_ context.Context, userID uuid.UUID) (string, error) {
	return f.users[userID], nil
}

func (f *fakeRepo) SourceWindow(_ context.Context, userID uuid.UUID, from, to types.Date, roleID *uuid.UUID, winLimit int) (sourceRows, error) {
	var out sourceRows
	if _, ok := f.ownedRole(userID, roleID); roleID != nil && !ok {
		return out, ErrRoleNotFound
	}
	for id, w := range f.wins {
		d := w.win.OccurredOn.Time
		if w.owner != userID {
			continue
		}
		if w.jobID == nil && !d.Before(from.Time) && !d.After(to.Time) {
			out.UnlinkedWinCount++
		}
		if roleID != nil && (w.jobID == nil || *w.jobID != *roleID) {
			continue
		}
		if d.Before(from.Time) {
			if out.LatestWinBefore == nil || d.After(out.LatestWinBefore.Time) {
				dd := w.win.OccurredOn
				out.LatestWinBefore = &dd
			}
			continue
		}
		if d.After(to.Time) {
			continue
		}
		var tags []SourceTag
		for _, t := range w.win.Tags {
			tags = append(tags, SourceTag{ID: t.ID, Name: t.Name, Colour: "#000000"})
		}
		out.Wins = append(out.Wins, SourceWin{ID: id, Title: w.win.Title, OccurredOn: w.win.OccurredOn, Category: w.win.Category, Tags: tags})
	}
	if len(out.Wins) > winLimit {
		out.Wins = out.Wins[:winLimit]
	}
	for id, c := range f.certs {
		if c.owner == userID {
			out.Certs = append(out.Certs, SourceCert{ID: id, Name: c.cert.Name, Provider: c.cert.Provider, Status: c.cert.Status, EarnedDate: c.cert.EarnedDate})
		}
	}
	for id, s := range f.skills {
		if s.owner == userID {
			out.Skills = append(out.Skills, SourceSkill{ID: id, Name: s.skill.Name, Evidence: s.skill.Evidence})
		}
	}
	return out, nil
}

// snapshotRole applies the role guard and stores the label snapshot, as the
// real insert and update do in one statement.
func (f *fakeRepo) snapshotRole(stored *Packet) error {
	stored.RoleLabel = nil
	if stored.RoleJobID == nil {
		return nil
	}
	label, ok := f.ownedRole(stored.UserID, stored.RoleJobID)
	if !ok {
		return ErrRoleNotFound
	}
	stored.RoleLabel = &label
	return nil
}

func (f *fakeRepo) CreatePacket(_ context.Context, p *Packet, items []Item) error {
	p.CreatedAt, p.UpdatedAt = time.Now(), time.Now()
	stored := *p
	if err := f.snapshotRole(&stored); err != nil {
		return err
	}
	stored.Document = roundTrip(p.Document)
	f.packets[p.ID] = stored
	f.items[p.ID] = roundTrip(items)
	return nil
}

func (f *fakeRepo) UpdatePacket(_ context.Context, p *Packet, items []Item) error {
	old, ok := f.packets[p.ID]
	if !ok || old.UserID != p.UserID {
		return ErrNotFound
	}
	p.UpdatedAt = time.Now()
	stored := *p
	if err := f.snapshotRole(&stored); err != nil {
		return err
	}
	stored.Document = roundTrip(p.Document)
	f.packets[p.ID] = stored
	f.items[p.ID] = roundTrip(items)
	return nil
}

func (f *fakeRepo) DeletePacket(_ context.Context, userID, id uuid.UUID) error {
	p, ok := f.packets[id]
	if !ok || p.UserID != userID {
		return ErrNotFound
	}
	delete(f.packets, id)
	delete(f.items, id)
	for lid, l := range f.links {
		if l.PacketID == id {
			delete(f.links, lid)
		}
	}
	return nil
}

func (f *fakeRepo) ListLinks(_ context.Context, userID, packetID uuid.UUID) ([]Link, error) {
	var out []Link
	for _, l := range f.links {
		if l.UserID == userID && l.PacketID == packetID {
			out = append(out, l.Link)
		}
	}
	return out, nil
}

func (f *fakeRepo) CountActiveLinks(_ context.Context, userID, packetID uuid.UUID, now time.Time) (int, error) {
	n := 0
	for _, l := range f.links {
		if l.UserID == userID && l.PacketID == packetID && linkStatus(l.Link, now) == LinkActive {
			n++
		}
	}
	return n, nil
}

func (f *fakeRepo) CreateLink(_ context.Context, l *Link, hash []byte) error {
	if p, ok := f.packets[l.PacketID]; !ok || p.UserID != l.UserID {
		return ErrNotFound
	}
	f.links[l.ID] = &fakeLink{Link: *l, hash: append([]byte(nil), hash...)}
	return nil
}

func (f *fakeRepo) GetLink(_ context.Context, userID, packetID, linkID uuid.UUID) (Link, error) {
	l, ok := f.links[linkID]
	if !ok || l.UserID != userID || l.PacketID != packetID {
		return Link{}, ErrNotFound
	}
	return l.Link, nil
}

func (f *fakeRepo) SetLinkExpiry(_ context.Context, userID, packetID, linkID uuid.UUID, expiresAt time.Time) (Link, error) {
	l, ok := f.links[linkID]
	if !ok || l.UserID != userID || l.PacketID != packetID || l.RevokedAt != nil {
		return Link{}, ErrNotFound
	}
	l.ExpiresAt = expiresAt
	return l.Link, nil
}

func (f *fakeRepo) RevokeLink(_ context.Context, userID, packetID, linkID uuid.UUID, now time.Time) (Link, error) {
	l, ok := f.links[linkID]
	if !ok || l.UserID != userID || l.PacketID != packetID {
		return Link{}, ErrNotFound
	}
	if l.RevokedAt == nil {
		t := now
		l.RevokedAt = &t
	}
	return l.Link, nil
}

// The fake ignores now and returns dead links too, so the service-level check
// is what the tests exercise.
func (f *fakeRepo) FindLinkByHash(_ context.Context, hash []byte, _ time.Time) (SharedLink, error) {
	for _, l := range f.links {
		if bytes.Equal(l.hash, hash) {
			p, ok := f.packets[l.PacketID]
			if !ok {
				return SharedLink{}, ErrNotFound
			}
			return SharedLink{LinkID: l.ID, OwnerID: l.UserID, ExpiresAt: l.ExpiresAt, RevokedAt: l.RevokedAt, Document: roundTrip(p.Document)}, nil
		}
	}
	return SharedLink{}, ErrNotFound
}

func (f *fakeRepo) RecordOpen(_ context.Context, linkID uuid.UUID, now time.Time) error {
	l, ok := f.links[linkID]
	if !ok || linkStatus(l.Link, now) != LinkActive {
		return nil
	}
	f.opens++
	l.OpenCount++
	if l.FirstOpenedAt == nil {
		t := now
		l.FirstOpenedAt = &t
	}
	t := now
	l.LastOpenedAt = &t
	return nil
}
