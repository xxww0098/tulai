package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/xxww0098/tulai/internal/provider"
)

const (
	// PageGen 是生图页的会话。
	PageGen = "gen"
	// PageWash 是洗图页的会话。
	PageWash = "wash"
	// PageFission 是裂变图片页的会话。
	PageFission = "fission"
)

// SessionPageKey returns the canonical provider-scoped session page key.
func SessionPageKey(id provider.ID, page string) string {
	return provider.MustByID(id).SessionPagePrefix() + page
}

func validSessionPage(page string) bool {
	switch page {
	case PageGen, PageWash, PageFission:
		return true
	}
	prefix, base, ok := strings.Cut(page, ":")
	if !ok {
		return false
	}
	if _, ok := provider.ByID(provider.ID(prefix)); !ok {
		return false
	}
	return base == PageGen || base == PageWash || base == PageFission
}

// Session 是某一页的一份工作区：提示词、参考图或源图、进度。
type Session struct {
	ID       int64
	Page     string
	Created  int64
	Updated  int64
	Prompts  string
	Images   string
	Progress float64
	ProgText string
	Active   bool
	Tasks    int
	Sources  []SessionSource
}

// SessionSource 记录一张原图在会话里的洗图进度。
// 没有记录或 Washed=false 都算未洗，成功后同时保留第一张结果路径。
type SessionSource struct {
	Path   string
	Washed bool
	Output string
}

// SessionTask 是会话里的一条任务。Outputs 用换行分隔结果路径。
type SessionTask struct {
	ID           int64
	SessionID    int64
	Ord          int
	Prompt       string
	Source       string
	Platform     string
	AccountID    int64
	AccountName  string
	Status       string
	Outputs      string
	Error        string
	At           int64
	ElapsedMS    int64
	Undispatched bool
	QualityNote  string
}

// normalizeSessionTask fills default Ord and returns a value copy suitable for caching/diffing.
func normalizeSessionTask(i int, item SessionTask) SessionTask {
	if item.Ord <= 0 {
		item.Ord = i + 1
	}
	item.ID = 0
	item.SessionID = 0
	return item
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Store) readDataVersionTx(tx *sql.Tx) (int64, bool) {
	var dv int64
	if err := tx.QueryRow(`PRAGMA data_version`).Scan(&dv); err != nil {
		return 0, false
	}
	return dv, true
}

func (s *Store) buildSessionSnapshot(items []SessionTask, sources []SessionSource) *sessionSnapshot {
	tCopy := make([]SessionTask, len(items))
	for i, it := range items {
		tCopy[i] = normalizeSessionTask(i, it)
	}
	sCopy := make(map[string]SessionSource, len(sources))
	for _, src := range sources {
		if strings.TrimSpace(src.Path) == "" {
			continue
		}
		sCopy[src.Path] = src
	}
	return &sessionSnapshot{tasks: tCopy, sources: sCopy}
}

// SaveActive 写入这一页的当前会话并把它标成活动。同页其他会话收起。
// sess.ID 为 0 或已经不存在时新建一行。当同一 Store 实例在无外部写入（PRAGMA data_version 未变）
// 的前提下连续保存同一会话时，按行 diff 仅写入发生变更的任务与源图。
func (s *Store) SaveActive(sess Session, items []SessionTask) (int64, error) {
	if s == nil {
		return 0, fmt.Errorf("配置库未打开")
	}
	if !validSessionPage(sess.Page) {
		return 0, fmt.Errorf("任务页无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("保存任务记录失败: %w", err)
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	id := sess.ID
	var curDV int64
	hasDV := false
	if dv, ok := s.readDataVersionTx(tx); ok {
		curDV, hasDV = dv, true
	}
	if id > 0 {
		var one int
		err := tx.QueryRow(`SELECT 1 FROM sessions WHERE id=?`, id).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			id = 0
		} else if err != nil {
			return 0, fmt.Errorf("保存任务记录失败: %w", err)
		}
	}
	if id > 0 {
		_, err = tx.Exec(`UPDATE sessions SET page=?, updated_at=?, prompts=?, images=?, progress=?, prog_text=?, active=1 WHERE id=?`,
			sess.Page, now, sess.Prompts, sess.Images, sess.Progress, sess.ProgText, id)
	} else {
		var res sql.Result
		res, err = tx.Exec(`INSERT INTO sessions(page, created_at, updated_at, prompts, images, progress, prog_text, active)
			VALUES(?,?,?,?,?,?,?,1)`, sess.Page, now, now, sess.Prompts, sess.Images, sess.Progress, sess.ProgText)
		if err == nil {
			id, err = res.LastInsertId()
		}
	}
	if err != nil {
		return 0, fmt.Errorf("保存任务记录失败: %w", err)
	}
	if _, err = tx.Exec(`UPDATE sessions SET active=0 WHERE page=? AND id<>?`, sess.Page, id); err != nil {
		return 0, fmt.Errorf("保存任务记录失败: %w", err)
	}

	// Incremental diff path guarded strictly by PRAGMA data_version.
	cached := s.sessionCache[id]
	canDiff := cached != nil && hasDV && cached.dataVersion == curDV
	if canDiff {
		// Verify normalized tasks have unique contiguous ords starting at 1 (matches full replacement semantics).
		contiguous := true
		for i, it := range items {
			n := normalizeSessionTask(i, it)
			if n.Ord != i+1 {
				contiguous = false
				break
			}
		}
		if contiguous {
			prevContiguous := true
			for i, pt := range cached.tasks {
				if pt.Ord != i+1 {
					prevContiguous = false
					break
				}
			}
			contiguous = prevContiguous
		}
		if contiguous {
			var diffUpdates []SessionTask
			var diffInserts []SessionTask
			minLen := min(len(items), len(cached.tasks))
			for i := 0; i < minLen; i++ {
				cur := normalizeSessionTask(i, items[i])
				if cur != cached.tasks[i] {
					diffUpdates = append(diffUpdates, cur)
				}
			}
			for i := minLen; i < len(items); i++ {
				diffInserts = append(diffInserts, normalizeSessionTask(i, items[i]))
			}
			// If diff is small (<50% of total), apply incremental updates.
			if len(items) == 0 || len(diffUpdates)+len(diffInserts) <= max(4, len(items)/2) {
				if len(items) < len(cached.tasks) {
					if _, err = tx.Exec(`DELETE FROM session_tasks WHERE session_id=? AND ord>?`, id, len(items)); err != nil {
						return 0, fmt.Errorf("保存任务记录失败: %w", err)
					}
				}
				if len(diffUpdates) > 0 {
					updStmt, err := tx.Prepare(`UPDATE session_tasks SET prompt=?, source=?, platform=?, account_id=?, account_name=?, status=?, outputs=?, error=?, at_unix=?, elapsed_ms=?, undispatched=?, quality_note=? WHERE session_id=? AND ord=?`)
					if err != nil {
						return 0, fmt.Errorf("保存任务记录失败: %w", err)
					}
					for _, item := range diffUpdates {
						if _, err = updStmt.Exec(item.Prompt, item.Source, item.Platform, item.AccountID, item.AccountName, item.Status, item.Outputs, item.Error, item.At, item.ElapsedMS, boolToInt(item.Undispatched), item.QualityNote, id, item.Ord); err != nil {
							updStmt.Close()
							return 0, fmt.Errorf("保存任务记录失败: %w", err)
						}
					}
					updStmt.Close()
				}
				if len(diffInserts) > 0 {
					insStmt, err := tx.Prepare(`INSERT INTO session_tasks(session_id, ord, prompt, source, platform, account_id, account_name, status, outputs, error, at_unix, elapsed_ms, undispatched, quality_note) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
					if err != nil {
						return 0, fmt.Errorf("保存任务记录失败: %w", err)
					}
					for _, item := range diffInserts {
						if _, err = insStmt.Exec(id, item.Ord, item.Prompt, item.Source, item.Platform, item.AccountID, item.AccountName, item.Status, item.Outputs, item.Error, item.At, item.ElapsedMS, boolToInt(item.Undispatched), item.QualityNote); err != nil {
							insStmt.Close()
							return 0, fmt.Errorf("保存任务记录失败: %w", err)
						}
					}
					insStmt.Close()
				}

				// Diff session_sources.
				curSources := make(map[string]SessionSource, len(sess.Sources))
				var srcUpserts []SessionSource
				for _, src := range sess.Sources {
					if strings.TrimSpace(src.Path) == "" {
						continue
					}
					curSources[src.Path] = src
					if prev, ok := cached.sources[src.Path]; !ok || prev != src {
						srcUpserts = append(srcUpserts, src)
					}
				}
				var srcDeletes []string
				for p := range cached.sources {
					if _, ok := curSources[p]; !ok {
						srcDeletes = append(srcDeletes, p)
					}
				}
				if len(srcDeletes) > 0 {
					delStmt, err := tx.Prepare(`DELETE FROM session_sources WHERE session_id=? AND path=?`)
					if err != nil {
						return 0, fmt.Errorf("保存洗图进度失败: %w", err)
					}
					for _, p := range srcDeletes {
						if _, err = delStmt.Exec(id, p); err != nil {
							delStmt.Close()
							return 0, fmt.Errorf("保存洗图进度失败: %w", err)
						}
					}
					delStmt.Close()
				}
				if len(srcUpserts) > 0 {
					srcStmt, err := tx.Prepare(`INSERT OR REPLACE INTO session_sources(session_id, path, washed, output, updated_at) VALUES(?,?,?,?,?)`)
					if err != nil {
						return 0, fmt.Errorf("保存洗图进度失败: %w", err)
					}
					for _, item := range srcUpserts {
						if _, err = srcStmt.Exec(id, item.Path, boolToInt(item.Washed), item.Output, now); err != nil {
							srcStmt.Close()
							return 0, fmt.Errorf("保存洗图进度失败: %w", err)
						}
					}
					srcStmt.Close()
				}

				// Update cached snapshot in place (zero full-slice/map reallocations).
				if err = tx.Commit(); err != nil {
					return 0, fmt.Errorf("保存任务记录失败: %w", err)
				}
				if s.sessionCache != nil {
					var dv int64
					if err := s.db.QueryRow(`PRAGMA data_version`).Scan(&dv); err == nil {
						if len(items) < len(cached.tasks) {
							cached.tasks = cached.tasks[:len(items)]
						}
						for _, u := range diffUpdates {
							cached.tasks[u.Ord-1] = u
						}
						if len(diffInserts) > 0 {
							cached.tasks = append(cached.tasks, diffInserts...)
						}
						for _, p := range srcDeletes {
							delete(cached.sources, p)
						}
						for _, src := range srcUpserts {
							cached.sources[src.Path] = src
						}
						cached.dataVersion = dv
					} else {
						delete(s.sessionCache, id)
					}
				}
				return id, nil
			}
		}
	}

	if _, err = tx.Exec(`DELETE FROM session_tasks WHERE session_id=?`, id); err != nil {
		return 0, fmt.Errorf("保存任务记录失败: %w", err)
	}
	if _, err = tx.Exec(`DELETE FROM session_sources WHERE session_id=?`, id); err != nil {
		return 0, fmt.Errorf("保存洗图进度失败: %w", err)
	}
	if len(items) > 0 {
		taskStmt, err := tx.Prepare(`INSERT INTO session_tasks(session_id, ord, prompt, source, platform, account_id, account_name, status, outputs, error, at_unix, elapsed_ms, undispatched, quality_note)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
		if err != nil {
			return 0, fmt.Errorf("保存任务记录失败: %w", err)
		}
		defer taskStmt.Close()
		for i, item := range items {
			ord := item.Ord
			if ord <= 0 {
				ord = i + 1
			}
			if _, err = taskStmt.Exec(
				id, ord, item.Prompt, item.Source, item.Platform, item.AccountID, item.AccountName, item.Status, item.Outputs, item.Error, item.At, item.ElapsedMS, boolToInt(item.Undispatched), item.QualityNote); err != nil {
				return 0, fmt.Errorf("保存任务记录失败: %w", err)
			}
		}
	}
	if len(sess.Sources) > 0 {
		srcStmt, err := tx.Prepare(`INSERT OR REPLACE INTO session_sources(session_id, path, washed, output, updated_at)
			VALUES(?,?,?,?,?)`)
		if err != nil {
			return 0, fmt.Errorf("保存洗图进度失败: %w", err)
		}
		defer srcStmt.Close()
		for _, item := range sess.Sources {
			if strings.TrimSpace(item.Path) == "" {
				continue
			}
			if _, err = srcStmt.Exec(id, item.Path, boolToInt(item.Washed), item.Output, now); err != nil {
				return 0, fmt.Errorf("保存洗图进度失败: %w", err)
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, fmt.Errorf("保存任务记录失败: %w", err)
	}
	if s.sessionCache != nil {
		snap := s.buildSessionSnapshot(items, sess.Sources)
		if err := s.db.QueryRow(`PRAGMA data_version`).Scan(&snap.dataVersion); err == nil {
			s.sessionCache[id] = snap
		} else {
			delete(s.sessionCache, id)
		}
	}
	return id, nil
}

// ActiveSession 读取这一页正在用的会话。没有时 ok 为 false，不是错误。
func (s *Store) ActiveSession(page string) (Session, []SessionTask, bool, error) {
	if s == nil {
		return Session{}, nil, false, fmt.Errorf("配置库未打开")
	}
	if !validSessionPage(page) {
		return Session{}, nil, false, fmt.Errorf("任务页无效")
	}
	return s.readSession("page=? AND active=1 ORDER BY updated_at DESC LIMIT 1", page)
}

// Session 按 id 读取会话和任务。
func (s *Store) Session(id int64) (Session, []SessionTask, error) {
	if s == nil {
		return Session{}, nil, fmt.Errorf("配置库未打开")
	}
	if id <= 0 {
		return Session{}, nil, fmt.Errorf("任务记录不存在")
	}
	sess, items, found, err := s.readSession("id=?", id)
	if err == nil && !found {
		return Session{}, nil, fmt.Errorf("任务记录不存在")
	}
	return sess, items, err
}

// The header, sources and tasks belong to the same SQLite read snapshot.
func (s *Store) readSession(predicate string, key any) (Session, []SessionTask, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Session{}, nil, false, fmt.Errorf("读取任务记录失败: %w", err)
	}
	defer tx.Rollback()
	var sess Session
	var active int
	err = tx.QueryRow(`SELECT id, page, created_at, updated_at, prompts, images, progress, prog_text, active
		FROM sessions WHERE `+predicate, key).Scan(&sess.ID, &sess.Page, &sess.Created, &sess.Updated, &sess.Prompts, &sess.Images, &sess.Progress, &sess.ProgText, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, nil, false, nil
	}
	if err != nil {
		return Session{}, nil, false, fmt.Errorf("读取任务记录失败: %w", err)
	}
	sess.Active = active != 0
	sess.Sources, err = loadSources(tx, sess.ID)
	if err != nil {
		return Session{}, nil, false, err
	}
	items, err := loadTasks(tx, sess.ID)
	if err != nil {
		return Session{}, nil, false, err
	}
	sess.Tasks = len(items)
	if err := tx.Commit(); err != nil {
		return Session{}, nil, false, fmt.Errorf("读取任务记录失败: %w", err)
	}
	return sess, items, true, nil
}

func loadTasks(tx *sql.Tx, sessionID int64) ([]SessionTask, error) {
	rows, err := tx.Query(`SELECT id, session_id, ord, prompt, source, platform, account_id, account_name, status, outputs, error, at_unix, COALESCE(elapsed_ms,0), COALESCE(undispatched,0), COALESCE(quality_note,'')
		FROM session_tasks WHERE session_id=? ORDER BY ord, id`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("读取任务记录失败: %w", err)
	}
	defer rows.Close()
	var out []SessionTask
	for rows.Next() {
		var item SessionTask
		var undispatched int
		if err := rows.Scan(&item.ID, &item.SessionID, &item.Ord, &item.Prompt, &item.Source, &item.Platform, &item.AccountID, &item.AccountName, &item.Status, &item.Outputs, &item.Error, &item.At, &item.ElapsedMS, &undispatched, &item.QualityNote); err != nil {
			return nil, fmt.Errorf("读取任务记录失败: %w", err)
		}
		item.Undispatched = undispatched != 0
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取任务记录失败: %w", err)
	}
	return out, nil
}

func loadSources(tx *sql.Tx, sessionID int64) ([]SessionSource, error) {
	rows, err := tx.Query(`SELECT path, washed, output FROM session_sources WHERE session_id=? ORDER BY path`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("读取洗图进度失败: %w", err)
	}
	defer rows.Close()
	var out []SessionSource
	for rows.Next() {
		var item SessionSource
		var washed int
		if err := rows.Scan(&item.Path, &washed, &item.Output); err != nil {
			return nil, fmt.Errorf("读取洗图进度失败: %w", err)
		}
		item.Washed = washed != 0
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取洗图进度失败: %w", err)
	}
	return out, nil
}
