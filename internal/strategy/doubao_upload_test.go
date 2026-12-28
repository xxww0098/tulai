package strategy

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xxww0098/tulai/internal/logging"
)

func setWashAttachTimeoutsForTest(t *testing.T, base, active, slice, toastSettle, retrySettle time.Duration) {
	t.Helper()
	origBase := washAttachBaseTimeout
	origActive := washAttachActiveTimeout
	origSlice := washAttachSliceTimeout
	origToast := washAttachToastSettle
	origRetry := washAttachRetrySettle
	washAttachBaseTimeout = base
	washAttachActiveTimeout = active
	washAttachSliceTimeout = slice
	washAttachToastSettle = toastSettle
	washAttachRetrySettle = retrySettle
	t.Cleanup(func() {
		washAttachBaseTimeout = origBase
		washAttachActiveTimeout = origActive
		washAttachSliceTimeout = origSlice
		washAttachToastSettle = origToast
		washAttachRetrySettle = origRetry
	})
}

func makeWashTestFiles(t *testing.T, names ...string) ([]string, []string) {
	t.Helper()
	dir := t.TempDir()
	files := make([]string, len(names))
	for i, name := range names {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("png-stub-"+name), 0o600); err != nil {
			t.Fatal(err)
		}
		files[i] = p
	}
	return files, names
}

func TestDoubaoWashUploadAcceptsAltOnlyCards(t *testing.T) {
	sess := newWashSessionFixture(t)
	if err := PrepareDoubaoTurns(sess); err != nil {
		t.Fatal(err)
	}
	if !sess.EvaluateBool(`(() => {
		window.__uploadClicks = 0;
		document.body.innerHTML =
			'<div data-testid="chat_input">' +
			'  <div id="sibling-cards" style="display:flex;gap:8px;min-height:10px"></div>' +
			'  <div class="guidance-input-surface">' +
			'    <textarea data-testid="chat_input_input" style="width:200px;height:40px"></textarea>' +
			'    <button data-testid="upload_file_button" style="width:36px;height:36px">上传</button>' +
			'    <input id="picker" type="file" data-testid="upload-file-input" multiple accept="image/*" style="display:none">' +
			'  </div>' +
			'</div>';
		const picker = document.getElementById('picker');
		const btn = document.querySelector('[data-testid="upload_file_button"]');
		btn.onclick = () => { window.__uploadClicks++; picker.click(); };
		const cards = document.getElementById('sibling-cards');
		picker.onchange = () => {
			for (const file of picker.files) {
				const card = document.createElement('div');
				card.dataset.testid = 'attachment-image-card';
				card.style.cssText = 'width:54px;height:54px;display:block';
				const img = document.createElement('img');
				img.alt = file.name;
				img.style.cssText = 'width:54px;height:54px;display:block';
				card.append(img);
				cards.append(card);
			}
		};
		return true;
	})()`) {
		t.Fatal("failed to mount alt-only sibling card fixture")
	}

	files, names := makeWashTestFiles(t, "tulai-alt-01.png", "tulai-alt-02.png")
	var d Doubao
	cleanup, err := d.PrepareWashBatch(files, names)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	if err := d.UploadFiles(sess, files); err != nil {
		t.Fatalf("UploadFiles failed: %v", err)
	}
	if clicks := sess.EvaluateInt(`window.__uploadClicks`); clicks != 1 {
		t.Fatalf("expected 1 batch upload click without fallback, got %d", clicks)
	}
}

func TestDoubaoWashUploadWaitsForActiveProgressbarAndLogsProgress(t *testing.T) {
	setWashAttachTimeoutsForTest(t, 160*time.Millisecond, 900*time.Millisecond, 60*time.Millisecond, 80*time.Millisecond, 120*time.Millisecond)
	sess := newWashSessionFixture(t)
	if err := PrepareDoubaoTurns(sess); err != nil {
		t.Fatal(err)
	}
	if !sess.EvaluateBool(`(() => {
		window.__uploadClicks = 0;
		document.body.innerHTML =
			'<div data-testid="chat_input">' +
			'  <div class="guidance-input-surface">' +
			'    <div id="cards" style="display:flex;gap:8px;min-height:10px"></div>' +
			'    <textarea data-testid="chat_input_input" style="width:200px;height:40px"></textarea>' +
			'    <button data-testid="upload_file_button" style="width:36px;height:36px">上传</button>' +
			'    <input id="picker" type="file" data-testid="upload-file-input" multiple accept="image/*" style="display:none">' +
			'  </div>' +
			'</div>';
		const picker = document.getElementById('picker');
		document.querySelector('[data-testid="upload_file_button"]').onclick = () => { window.__uploadClicks++; picker.click(); };
		const cards = document.getElementById('cards');
		picker.onchange = () => {
			for (const file of picker.files) {
				const card = document.createElement('div');
				card.dataset.testid = 'attachment-image-card';
				card.setAttribute('aria-label', file.name);
				card.style.cssText = 'width:54px;height:54px;display:block;position:relative';
				const bar = document.createElement('div');
				bar.setAttribute('role', 'progressbar');
				bar.setAttribute('aria-valuenow', '45');
				bar.style.cssText = 'width:40px;height:40px;display:block';
				bar.textContent = '45%';
				card.append(bar);
				cards.append(card);
				setTimeout(() => bar.remove(), 260);
			}
		};
		return true;
	})()`) {
		t.Fatal("failed to mount progressbar fixture")
	}

	before := len(logging.Log.Entries())
	files, names := makeWashTestFiles(t, "secret-01.png", "secret-02.png")
	var d Doubao
	cleanup, err := d.PrepareWashBatch(files, names)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	if err := d.UploadFiles(sess, files); err != nil {
		t.Fatalf("expected active progressbar upload to finish cleanly, got: %v", err)
	}
	if clicks := sess.EvaluateInt(`window.__uploadClicks`); clicks != 1 {
		t.Fatalf("expected 1 upload click, got %d", clicks)
	}
	rows := logging.Log.Entries()[before:]
	sawWaiting := false
	for _, row := range rows {
		if strings.Contains(row.Text, "豆包附件等待中") {
			sawWaiting = true
		}
		for _, name := range names {
			if strings.Contains(row.Text, name) {
				t.Fatalf("diagnostic log leaked raw filename %q: %s", name, row.Text)
			}
		}
	}
	if !sawWaiting {
		t.Fatalf("expected waiting progress log during active progressbar upload; got %d log entries", len(rows))
	}
}

func TestDoubaoWashUploadFailsFastOnRejectionToastWithoutFallback(t *testing.T) {
	setWashAttachTimeoutsForTest(t, 2*time.Second, 3*time.Second, 200*time.Millisecond, 100*time.Millisecond, 200*time.Millisecond)
	sess := newWashSessionFixture(t)
	if err := PrepareDoubaoTurns(sess); err != nil {
		t.Fatal(err)
	}
	if !sess.EvaluateBool(`(() => {
		window.__uploadClicks = 0;
		document.body.innerHTML =
			'<div data-testid="chat_input">' +
			'  <div class="guidance-input-surface">' +
			'    <div id="cards" style="display:flex;gap:8px;min-height:10px"></div>' +
			'    <textarea data-testid="chat_input_input" style="width:200px;height:40px"></textarea>' +
			'    <button data-testid="upload_file_button" style="width:36px;height:36px">上传</button>' +
			'    <input id="picker" type="file" data-testid="upload-file-input" multiple accept="image/*" style="display:none">' +
			'  </div>' +
			'</div>';
		const picker = document.getElementById('picker');
		document.querySelector('[data-testid="upload_file_button"]').onclick = () => { window.__uploadClicks++; picker.click(); };
		const cards = document.getElementById('cards');
		picker.onchange = () => {
			// Only mount the first card and emit a rejection toast.
			const file = picker.files[0];
			const card = document.createElement('div');
			card.dataset.testid = 'attachment-image-card';
			card.setAttribute('aria-label', file.name);
			card.style.cssText = 'width:54px;height:54px;display:block';
			const del = document.createElement('button');
			del.dataset.testid = 'attachment-delete-btn';
			del.setAttribute('aria-label', 'delete');
			del.style.cssText = 'width:16px;height:16px;display:block';
			del.onclick = () => card.remove();
			card.append(del);
			cards.append(card);

			const toast = document.createElement('div');
			toast.setAttribute('role', 'alert');
			toast.style.cssText = 'position:fixed;top:16px;left:16px;padding:8px;display:block';
			toast.textContent = '未上传暂不支持的格式类型';
			document.body.append(toast);
		};
		return true;
	})()`) {
		t.Fatal("failed to mount rejection toast fixture")
	}

	files, names := makeWashTestFiles(t, "reject-01.png", "reject-02.png")
	var d Doubao
	cleanup, err := d.PrepareWashBatch(files, names)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	start := time.Now()
	err = d.UploadFiles(sess, files)
	elapsed := time.Since(start)
	if !errors.Is(err, errWashUploadRejected) || !strings.Contains(err.Error(), "格式不受支持") {
		t.Fatalf("expected errWashUploadRejected with 格式不受支持, got %v", err)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("expected fast fail on rejection toast, took %v", elapsed)
	}
	if clicks := sess.EvaluateInt(`window.__uploadClicks`); clicks != 1 {
		t.Fatalf("expected no sequential fallback after rejection toast, got %d clicks", clicks)
	}
	if remaining := sess.EvaluateInt(`document.querySelectorAll('[data-testid="attachment-image-card"]').length`); remaining != 0 {
		t.Fatalf("expected partial card to be cleared after rejection, got %d remaining", remaining)
	}
}

func TestDoubaoWashUploadFailsFastOnRetryCardWithoutFallback(t *testing.T) {
	setWashAttachTimeoutsForTest(t, 2*time.Second, 3*time.Second, 200*time.Millisecond, 100*time.Millisecond, 120*time.Millisecond)
	sess := newWashSessionFixture(t)
	if err := PrepareDoubaoTurns(sess); err != nil {
		t.Fatal(err)
	}
	if !sess.EvaluateBool(`(() => {
		window.__uploadClicks = 0;
		document.body.innerHTML =
			'<div data-testid="chat_input">' +
			'  <div class="guidance-input-surface">' +
			'    <div id="cards" style="display:flex;gap:8px;min-height:10px"></div>' +
			'    <textarea data-testid="chat_input_input" style="width:200px;height:40px"></textarea>' +
			'    <button data-testid="upload_file_button" style="width:36px;height:36px">上传</button>' +
			'    <input id="picker" type="file" data-testid="upload-file-input" multiple accept="image/*" style="display:none">' +
			'  </div>' +
			'</div>';
		const picker = document.getElementById('picker');
		document.querySelector('[data-testid="upload_file_button"]').onclick = () => { window.__uploadClicks++; picker.click(); };
		const cards = document.getElementById('cards');
		picker.onchange = () => {
			for (const [idx, file] of Array.from(picker.files).entries()) {
				const card = document.createElement('div');
				card.dataset.testid = 'attachment-image-card';
				card.setAttribute('aria-label', file.name);
				card.style.cssText = 'width:54px;height:54px;display:block;position:relative';
				const del = document.createElement('button');
				del.dataset.testid = 'attachment-delete-btn';
				del.setAttribute('aria-label', 'delete');
				del.style.cssText = 'width:16px;height:16px;display:block';
				del.onclick = () => card.remove();
				card.append(del);
				if (idx === 1) {
					const mask = document.createElement('div');
					mask.className = 'retryMask-xyz';
					mask.style.cssText = 'width:40px;height:40px;display:block';
					card.append(mask);
				}
				cards.append(card);
			}
		};
		return true;
	})()`) {
		t.Fatal("failed to mount retry card fixture")
	}

	files, names := makeWashTestFiles(t, "retry-01.png", "retry-02.png")
	var d Doubao
	cleanup, err := d.PrepareWashBatch(files, names)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	start := time.Now()
	err = d.UploadFiles(sess, files)
	elapsed := time.Since(start)
	if !errors.Is(err, errWashUploadRejected) {
		t.Fatalf("expected errWashUploadRejected on retry card, got %v", err)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("expected fast fail on retry card, took %v", elapsed)
	}
	if clicks := sess.EvaluateInt(`window.__uploadClicks`); clicks != 1 {
		t.Fatalf("expected no sequential fallback after retry card, got %d clicks", clicks)
	}
	if remaining := sess.EvaluateInt(`document.querySelectorAll('[data-testid="attachment-image-card"]').length`); remaining != 0 {
		t.Fatalf("expected cards to be cleared after retry failure, got %d remaining", remaining)
	}
}

func TestDoubaoClearWashAttachmentsRefusesOutOfScopeCards(t *testing.T) {
	sess := newWashSessionFixture(t)
	if err := PrepareDoubaoTurns(sess); err != nil {
		t.Fatal(err)
	}
	if !sess.EvaluateBool(`(() => {
		document.body.innerHTML =
			'<div id="outside" data-testid="attachment-image-card" aria-label="stray.png" style="width:54px;height:54px;display:block"></div>' +
			'<div data-testid="chat_input">' +
			'  <div class="guidance-input-surface">' +
			'    <textarea data-testid="chat_input_input" style="width:200px;height:40px"></textarea>' +
			'    <button data-testid="upload_file_button" style="width:36px;height:36px">上传</button>' +
			'  </div>' +
			'</div>';
		return true;
	})()`) {
		t.Fatal("failed to mount out-of-scope card fixture")
	}
	if clearWashAttachments(sess) {
		t.Fatal("clearWashAttachments must return false when visible attachment cards exist outside composer scope")
	}
}

func TestDoubaoCheckWashAttachmentsImmediateRejectsRetryCard(t *testing.T) {
	sess := newWashSessionFixture(t)
	if err := PrepareDoubaoTurns(sess); err != nil {
		t.Fatal(err)
	}
	if !sess.EvaluateBool(`(() => {
		document.body.innerHTML =
			'<div data-testid="chat_input">' +
			'  <div class="guidance-input-surface">' +
			'    <div data-testid="attachment-image-card" aria-label="imm-01.png" style="width:54px;height:54px;display:block">' +
			'      <div id="mask" class="retry-mask-a1" style="width:40px;height:40px;display:block"></div>' +
			'    </div>' +
			'    <textarea data-testid="chat_input_input" style="width:200px;height:40px"></textarea>' +
			'    <button data-testid="upload_file_button" style="width:36px;height:36px">上传</button>' +
			'  </div>' +
			'</div>';
		return true;
	})()`) {
		t.Fatal("failed to mount immediate retry card fixture")
	}
	err := checkWashAttachmentsSet(sess, []string{"imm-01.png"}, false)
	if !errors.Is(err, errWashUploadRejected) {
		t.Fatalf("expected immediate check to reject retry card with errWashUploadRejected, got %v", err)
	}
	if !sess.EvaluateBool(`document.getElementById('mask').remove(), true`) {
		t.Fatal("failed to remove retry mask")
	}
	if err := checkWashAttachmentsSet(sess, []string{"imm-01.png"}, false); err != nil {
		t.Fatalf("expected immediate check to pass after retry mask removed, got %v", err)
	}
}
