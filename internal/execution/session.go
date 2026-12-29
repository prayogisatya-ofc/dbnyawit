package execution

import (
	"context"
	"time"

	"dbnyawit/internal/domain"
)

func (s *Service) lockSession(tabID string) (*session, func(), error) {
	s.mu.Lock()
	ses := s.sessions[tabID]
	s.mu.Unlock()
	if ses == nil {
		return nil, func() {}, nil
	}
	if !ses.mu.TryLock() {
		return nil, nil, domain.NewError(domain.CodeConflict, "Tab ini lagi menjalankan query")
	}
	return ses, ses.mu.Unlock, nil
}

// SetDatabase switches the tab's session. Changing profile needs CloseSession.
func (s *Service) SetDatabase(tabID, database string) (SessionInfo, error) {
	ses, unlock, err := s.lockSession(tabID)
	if err != nil {
		return SessionInfo{}, err
	}
	defer unlock()
	if ses == nil || !ses.Open {
		if ses != nil {
			ses.Database = database
			ses.publish()
		}
		return SessionInfo{TabID: tabID, Database: database, Tx: TxNone, AutoCommit: true}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := ses.owner.Adapter.InitSession(ctx, ses.conn, database); err != nil {
		return ses.SessionInfo, ses.owner.Adapter.MapError(err)
	}
	if err := s.refresh(ctx, ses.owner, ses, nil); err != nil {
		return ses.SessionInfo, ses.owner.Adapter.MapError(err)
	}
	ses.publish()
	return ses.SessionInfo, nil
}

// OpenTransactions lists tabs whose transaction would be lost on exit.
func (s *Service) OpenTransactions(profileID string) []SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []SessionInfo{}
	for _, ses := range s.sessions {
		x := ses.pub.Load()
		if x.Open && x.Tx != TxNone && (profileID == "" || x.ProfileID == profileID) {
			out = append(out, *x)
		}
	}
	return out
}

// CloseSession ends a tab. With an open transaction, force must be true: the
// server then rolls it back. It is never committed implicitly.
func (s *Service) CloseSession(tabID string, force bool) error {
	s.mu.Lock()
	ses := s.sessions[tabID]
	jobs := []string{s.tabJob[tabID], s.tabJob[tabID+"/browse"], s.tabJob[tabID+"/count"]}
	s.mu.Unlock()
	if ses != nil && ses.pub.Load().Open && ses.pub.Load().Tx != TxNone && !force {
		return domain.NewError(domain.CodeConfirm, "Tab ini masih punya transaksi terbuka")
	}
	for _, id := range jobs {
		if id != "" {
			s.Release(id)
		}
	}
	s.mu.Lock()
	delete(s.tabJob, tabID)
	delete(s.tabJob, tabID+"/browse")
	delete(s.tabJob, tabID+"/count")
	delete(s.sessions, tabID)
	s.mu.Unlock()
	if ses != nil {
		ses.mu.Lock() // waits for a cancelled job to finish
		defer ses.mu.Unlock()
		s.dropSession(ses.owner, ses)
	}
	return nil
}

// CloseProfile ends every job and session of a profile.
func (s *Service) CloseProfile(profileID string) {
	s.mu.Lock()
	tabs := map[string]bool{}
	for t, x := range s.sessions {
		if x.pub.Load().ProfileID == profileID {
			tabs[t] = true
		}
	}
	var jobs []*Job
	for _, j := range s.jobs {
		if j.snap.ProfileID == profileID {
			jobs = append(jobs, j)
		}
	}
	s.mu.Unlock()
	for _, j := range jobs {
		if sn := j.Snapshot(); !sn.State.Final() {
			_ = s.Cancel(sn.ID)
		}
	}
	for t := range tabs {
		s.mu.Lock()
		ses := s.sessions[t]
		s.mu.Unlock()
		if ses != nil {
			ses.mu.Lock()
			s.dropSession(ses.owner, ses)
			ses.mu.Unlock()
		}
	}
	for _, j := range jobs {
		select {
		case <-j.done:
		case <-time.After(cancelGrace):
		}
	}
}

// Tx controls the tab's transaction: begin, commit, rollback, or toggling
// auto-commit ("autocommit-on", "autocommit-off").
func (s *Service) Tx(tabID, action string) (SessionInfo, error) {
	ses, unlock, err := s.lockSession(tabID)
	if err != nil {
		return SessionInfo{}, err
	}
	defer unlock()
	if ses == nil || !ses.Open {
		return SessionInfo{}, domain.NewError(domain.CodeValidation, "Jalankan query dulu: tab ini belum punya sesi")
	}
	ts := ses.owner.Adapter.Engine().Dialect() == domain.DialectTSQL
	pick := func(t, m string) string {
		if ts {
			return t
		}
		return m
	}
	var q string
	next, auto := ses.Tx, ses.AutoCommit
	switch action {
	case "begin":
		if ses.Tx == TxActive {
			return ses.SessionInfo, domain.NewError(domain.CodeConflict, "Sudah ada transaksi yang terbuka")
		}
		q, next = pick("BEGIN TRANSACTION", "START TRANSACTION"), TxActive
	case "commit":
		q, next = pick("IF @@TRANCOUNT > 0 COMMIT", "COMMIT"), TxNone
	case "rollback":
		q, next = pick("IF @@TRANCOUNT > 0 ROLLBACK", "ROLLBACK"), TxNone
	case "autocommit-on":
		// Both servers would commit implicitly here, so ask first.
		if ses.Tx != TxNone {
			return ses.SessionInfo, domain.NewError(domain.CodeConflict, "Commit atau rollback dulu transaksi yang terbuka")
		}
		q, auto = pick("SET IMPLICIT_TRANSACTIONS OFF", "SET autocommit = 1"), true
	case "autocommit-off":
		q, auto = pick("SET IMPLICIT_TRANSACTIONS ON", "SET autocommit = 0"), false
	default:
		return ses.SessionInfo, domain.NewError(domain.CodeValidation, "Aksi transaksi tidak dikenal")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := ses.conn.ExecContext(ctx, q); err != nil {
		e := ses.owner.Adapter.MapError(err)
		if _, perr := ses.owner.Adapter.SessionID(ctx, ses.conn); perr != nil {
			s.dropSession(ses.owner, ses)
			if action == "commit" {
				e = domain.WrapError(domain.CodeUnknown, err, "Koneksi terputus waktu COMMIT, jadi belum pasti perubahannya tersimpan atau tidak. COMMIT tidak diulang.")
			}
		}
		return ses.SessionInfo, e
	}
	ses.Tx, ses.AutoCommit = next, auto
	ses.publish()
	return ses.SessionInfo, nil
}
