package tasks

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/xxww0098/tulai/internal/logging"
)

// PlatformInFlight 是豆包、千问自动模式下的默认同时出图上限。
const PlatformInFlight = 2

// MaxPlatformInFlight 是用户手动调高并发时，单平台允许的同时出图上限。
const MaxPlatformInFlight = 8

// sameExitStagger 是同平台共享同一代理出口的两个账号之间的错峰派发间隔。
const sameExitStagger = 2500 * time.Millisecond

// qianwenSameExitStagger 针对千问同出口 IP 放宽错峰间隔，降低同出口并发突发触发风控的概率。
var qianwenSameExitStagger = 8 * time.Second

// sameExitRiskCooldown 在共享出口账号触发限流或安全验证后，让同出口其余账号错峰退避。
var sameExitRiskCooldown = 15 * time.Second

func sameExitStaggerFor(platform string) time.Duration {
	if platform == "千问" || platform == "千问国际" {
		return qianwenSameExitStagger
	}
	return sameExitStagger
}

func taskHitExitRisk(t Task) bool {
	if t.Status == StatusNeedsUser {
		return true
	}
	if t.Error == "" {
		return false
	}
	kind := classifyFault(errors.New(t.Error))
	return kind == faultRate || kind == faultCaptcha || strings.Contains(t.Error, "验证") || strings.Contains(t.Error, "滑块")
}

func (e *Engine) noteExitRisk(platform string, id int64) {
	if e == nil || id <= 0 {
		return
	}
	if e.browsers == nil && e.opts.SendWait <= 0 {
		return
	}
	exitKey := e.sharedExitKey(platform, id)
	if exitKey == "" {
		return
	}
	e.mu.Lock()
	sched := e.activeSched
	e.mu.Unlock()
	if sched == nil {
		return
	}
	cooldown := sameExitRiskCooldown
	if cooldown <= 0 {
		return
	}
	sched.markExit(exitKey, time.Now().Add(cooldown))
	logging.Log.Info("[queue] 同出口账号「%s」遇到限流/验证，同出口其余%s账号错峰退避 %ds", e.accountName(id), platform, max(1, int(cooldown/time.Second)))
}

type exitHold struct {
	until     time.Time
	byAccount int64
}

type schedSnap struct {
	busy           map[int64]bool
	paused         map[int64]bool
	busyExitCount  map[string]int
	ready          map[int64]time.Time
	exitReady      map[string]time.Time
	exitStagger    map[string]exitHold
	activeTotal    int
	activePlatform int
	busyTotal      int
	busyPlatform   int
}

func (ss schedSnap) exitWaitFor(key string, accountID int64, now time.Time) time.Time {
	return exitWaitForState(ss.exitReady, ss.exitStagger, key, accountID, now)
}

func exitWaitForState(exitReady map[string]time.Time, exitStagger map[string]exitHold, key string, accountID int64, now time.Time) time.Time {
	if key == "" {
		return time.Time{}
	}
	var out time.Time
	if until := exitReady[key]; now.Before(until) {
		out = until
	}
	if st := exitStagger[key]; now.Before(st.until) && (accountID == 0 || st.byAccount == 0 || st.byAccount != accountID) {
		if st.until.After(out) {
			out = st.until
		}
	}
	return out
}

// slotSched 只在派发的一瞬间占用名额，出图过程中不拿这把锁。
// 区分风控退避（exitReady，对同出口全部账号生效）与派发错峰（exitStagger，仅对同出口其他账号生效，避免同账号自阻断），
// 并在账号进入人工验证码等待时暂时释放并发计数名额（paused），保持账号独占但允许其他健康账号补位。
type slotSched struct {
	mu           sync.Mutex
	busy         map[int64]bool
	paused       map[int64]bool
	busyPlatform map[int64]string
	busyExit     map[int64]string
	ready        map[int64]time.Time
	exitReady    map[string]time.Time
	exitStagger  map[string]exitHold
	notify       chan struct{}
}

func (s *slotSched) exitWait(key string, now time.Time) time.Time {
	return s.exitWaitFor(key, 0, now)
}

func (s *slotSched) exitWaitFor(key string, accountID int64, now time.Time) time.Time {
	if key == "" {
		return time.Time{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return exitWaitForState(s.exitReady, s.exitStagger, key, accountID, now)
}

func (s *slotSched) markExit(key string, until time.Time) {
	if key == "" || until.IsZero() {
		return
	}
	s.mu.Lock()
	if s.exitReady == nil {
		s.exitReady = map[string]time.Time{}
	}
	if until.After(s.exitReady[key]) {
		s.exitReady[key] = until
	}
	s.mu.Unlock()
}

func (s *slotSched) snap() (map[int64]bool, map[int64]time.Time) {
	ss := s.snapFor("")
	return ss.busy, ss.ready
}

func (s *slotSched) activeCountsLocked(platform string) (activeTotal, activePlatform, busyPlatform int) {
	for slot := range s.busy {
		if platform != "" && s.busyPlatform[slot] == platform {
			busyPlatform++
		}
		if s.paused[slot] {
			continue
		}
		activeTotal++
		if platform != "" && s.busyPlatform[slot] == platform {
			activePlatform++
		}
	}
	return activeTotal, activePlatform, busyPlatform
}

func (s *slotSched) snapFor(platform string) schedSnap {
	s.mu.Lock()
	defer s.mu.Unlock()
	busy := make(map[int64]bool, len(s.busy))
	for k, v := range s.busy {
		busy[k] = v
	}
	var paused map[int64]bool
	if len(s.paused) > 0 {
		paused = make(map[int64]bool, len(s.paused))
		for k, v := range s.paused {
			if v {
				paused[k] = true
			}
		}
	}
	var busyExitCount map[string]int
	if len(s.busyExit) > 0 {
		busyExitCount = make(map[string]int, len(s.busyExit))
		for slot, key := range s.busyExit {
			if s.busy[slot] && key != "" {
				busyExitCount[key]++
			}
		}
	}
	ready := make(map[int64]time.Time, len(s.ready))
	for k, v := range s.ready {
		ready[k] = v
	}
	var exitReady map[string]time.Time
	if len(s.exitReady) > 0 {
		exitReady = make(map[string]time.Time, len(s.exitReady))
		for k, v := range s.exitReady {
			exitReady[k] = v
		}
	}
	var exitStagger map[string]exitHold
	if len(s.exitStagger) > 0 {
		exitStagger = make(map[string]exitHold, len(s.exitStagger))
		for k, v := range s.exitStagger {
			exitStagger[k] = v
		}
	}
	activeTotal, activePlatform, busyPlatform := s.activeCountsLocked(platform)
	return schedSnap{
		busy:           busy,
		paused:         paused,
		busyExitCount:  busyExitCount,
		ready:          ready,
		exitReady:      exitReady,
		exitStagger:    exitStagger,
		activeTotal:    activeTotal,
		activePlatform: activePlatform,
		busyTotal:      len(s.busy),
		busyPlatform:   busyPlatform,
	}
}

// claim 占一个名额。atLimit 说明失败是因为并发上限已经满了（不是这个名额
// 自己忙）：这时候后面的任务也不该再往后找，否则它们会抢在队首任务前面跑。
func (s *slotSched) claim(slot int64, now time.Time, limit int) (claimed, atLimit bool) {
	ok, lim, _ := s.claimFor(slot, "", "", 0, now, 0, limit)
	return ok, lim
}

// claimFor 在单把锁内原子检查账号忙碌、发送间隔、平台/全局并发上限及共享出口错峰，
// 仅在真正占槽成功后才写入 exitStagger，消除并发竞态导致的虚假错峰污染。
func (s *slotSched) claimFor(slot int64, platform, exitKey string, stagger time.Duration, now time.Time, platLimit, globalLimit int) (claimed, atLimit bool, exitUntil time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[slot] || now.Before(s.ready[slot]) {
		return false, false, time.Time{}
	}
	activeTotal, activePlat, busyPlat := s.activeCountsLocked(platform)
	if globalLimit == 1 {
		if len(s.busy) >= 1 {
			return false, true, time.Time{}
		}
	} else if globalLimit > 1 {
		if activeTotal >= globalLimit {
			return false, true, time.Time{}
		}
	}
	if platLimit == 1 {
		if busyPlat >= 1 {
			return false, true, time.Time{}
		}
	} else if platLimit > 1 {
		if activePlat >= platLimit {
			return false, true, time.Time{}
		}
	}
	if until := exitWaitForState(s.exitReady, s.exitStagger, exitKey, slot, now); !until.IsZero() {
		return false, false, until
	}
	if s.busy == nil {
		s.busy = map[int64]bool{}
	}
	if s.busyPlatform == nil {
		s.busyPlatform = map[int64]string{}
	}
	if s.busyExit == nil {
		s.busyExit = map[int64]string{}
	}
	s.busy[slot] = true
	if platform != "" {
		s.busyPlatform[slot] = platform
	}
	if exitKey != "" {
		s.busyExit[slot] = exitKey
		if stagger > 0 {
			if s.exitStagger == nil {
				s.exitStagger = map[string]exitHold{}
			}
			until := now.Add(stagger)
			if until.After(s.exitStagger[exitKey].until) {
				s.exitStagger[exitKey] = exitHold{until: until, byAccount: slot}
			}
		}
	}
	return true, false, time.Time{}
}

func (s *slotSched) setPaused(slot int64, paused bool) {
	if s == nil || slot <= 0 {
		return
	}
	s.mu.Lock()
	if paused {
		if !s.busy[slot] {
			s.mu.Unlock()
			return
		}
		if s.paused == nil {
			s.paused = map[int64]bool{}
		}
		if s.paused[slot] {
			s.mu.Unlock()
			return
		}
		s.paused[slot] = true
	} else {
		if !s.paused[slot] {
			s.mu.Unlock()
			return
		}
		delete(s.paused, slot)
	}
	s.mu.Unlock()
	if paused {
		s.ping()
	}
}

func (s *slotSched) unclaim(slot int64) {
	s.mu.Lock()
	delete(s.busy, slot)
	delete(s.paused, slot)
	delete(s.busyPlatform, slot)
	delete(s.busyExit, slot)
	s.mu.Unlock()
	s.ping()
}

func (s *slotSched) finish(busySlot, readySlot int64, ready time.Time) {
	s.mu.Lock()
	delete(s.busy, busySlot)
	delete(s.paused, busySlot)
	delete(s.busyPlatform, busySlot)
	delete(s.busyExit, busySlot)
	if s.ready == nil {
		s.ready = map[int64]time.Time{}
	}
	if ready.IsZero() {
		delete(s.ready, readySlot)
	} else {
		s.ready[readySlot] = ready
	}
	s.mu.Unlock()
	s.ping()
}

func (e *Engine) setSlotPaused(id int64, paused bool) {
	if e == nil || id <= 0 {
		return
	}
	e.mu.Lock()
	sched := e.activeSched
	e.mu.Unlock()
	if sched != nil {
		sched.setPaused(e.slotKey(id), paused)
	}
}

func (s *slotSched) ping() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.notify != nil {
		close(s.notify)
		s.notify = make(chan struct{})
	}
}

func (s *slotSched) watch() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.notify
}
