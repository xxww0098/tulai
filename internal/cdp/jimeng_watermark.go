package cdp

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

const (
	jimengAppID               = "513695"
	jimengPF                  = "7"
	jimengAppVR               = "8.4.0"
	jimengWatermarkGetPath    = "/mweb/v1/get_settings"
	jimengWatermarkUpdatePath = "/mweb/v1/update_settings"
)

// JimengWatermarkResult 记录即梦官方「去除AI生成水印」账号开关的检查与自动开启结果。
type JimengWatermarkResult struct {
	OK             bool   `json:"ok"`
	AlreadyEnabled bool   `json:"alreadyEnabled"`
	Updated        bool   `json:"updated"`
	Skipped        bool   `json:"skipped"`
	Error          string `json:"error,omitempty"`
}

func jimengSignHeader(pathname, pf, appvr, tdid string, deviceTime int64) string {
	tail := pathname
	if len(tail) > 7 {
		tail = tail[len(tail)-7:]
	}
	raw := fmt.Sprintf("9e2c|%s|%s|%s|%d|%s|11ac", tail, pf, appvr, deviceTime, tdid)
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// jimengEnsureWatermarkJS 在已登录的即梦（jimeng.jianying.com）同源页面内：
// 1) 调用 POST /mweb/v1/get_settings 读取账号 user_custom_settings.close_watermark；
// 2) 未开启时自动调用 POST /mweb/v1/update_settings 开启 close_watermark 与 close_watermark_popup_tip；
// 3) 同步写入 localStorage["WATERMARK_SETTING"] 与会话幂等标记，非即梦域名或已确认时零请求跳过。
const jimengEnsureWatermarkJS = `(async (cfg) => {
	const out = {
		ok: false,
		alreadyEnabled: false,
		updated: false,
		skipped: false,
		error: '',
	};
	const host = String((typeof location !== 'undefined' && location.hostname) || '').toLowerCase();
	if (!/(^|\.)jimeng\.jianying\.com$/i.test(host)) {
		out.skipped = true;
		return out;
	}
	const win = typeof window !== 'undefined' ? window : globalThis;
	if (!cfg || !cfg.force) {
		if (win.__tulaiJimengWatermarkClosed === true) {
			out.ok = true;
			out.alreadyEnabled = true;
			out.skipped = true;
			return out;
		}
		if (Number(win.__tulaiJimengWatermarkRetryAt || 0) > Date.now()) {
			out.skipped = true;
			out.error = 'cooldown';
			return out;
		}
	}
	const syncLocalCache = () => {
		win.__tulaiJimengWatermarkClosed = true;
		win.__tulaiJimengWatermarkRetryAt = 0;
		try {
			if (typeof localStorage !== 'undefined' && localStorage && typeof localStorage.setItem === 'function') {
				localStorage.setItem('WATERMARK_SETTING', JSON.stringify({
					closeWatermark: true,
					closeWatermarkPopupTip: true,
				}));
			}
		} catch (e) {}
	};
	const markRetryCooldown = () => {
		if (win.__tulaiJimengWatermarkClosed !== true) {
			win.__tulaiJimengWatermarkRetryAt = Date.now() + 60000;
		}
	};
	const isApiOk = (body) => {
		if (!body || typeof body !== 'object') return false;
		if (body.ret !== undefined && body.ret !== null) {
			const r = String(body.ret).trim().toLowerCase();
			if (r !== '' && r !== '0' && r !== 'success') return false;
		}
		if (body.code !== undefined && body.code !== null && Number(body.code) !== 0) return false;
		if (body.error_code !== undefined && body.error_code !== null && Number(body.error_code) !== 0) return false;
		if (body.err_no !== undefined && body.err_no !== null && Number(body.err_no) !== 0) return false;
		if (body.status_code !== undefined && body.status_code !== null && Number(body.status_code) !== 0) return false;
		if (body.BaseResp && typeof body.BaseResp === 'object' && body.BaseResp.StatusCode !== undefined && Number(body.BaseResp.StatusCode) !== 0) {
			return false;
		}
		return true;
	};
	const postSigned = async (path, sign, payload) => {
		const ctrl = typeof AbortController === 'function' ? new AbortController() : null;
		const timer = ctrl ? setTimeout(() => { try { ctrl.abort(); } catch (e) {} }, 3000) : null;
		try {
			const res = await fetch(path, {
				method: 'POST',
				credentials: 'include',
				headers: {
					'Content-Type': 'application/json',
					appid: String(cfg.appId || ''),
					pf: String(cfg.pf || ''),
					appvr: String(cfg.appvr || ''),
					'sign-ver': '1',
					'device-time': String(cfg.deviceTime || ''),
					tdid: String(cfg.tdid || ''),
					sign: String(sign || ''),
				},
				body: JSON.stringify(payload || {}),
				signal: ctrl ? ctrl.signal : undefined,
			});
			if (!res) return { httpOk: false, status: 0, body: null };
			let body = null;
			try {
				body = await res.json();
			} catch (e) {
				body = null;
			}
			return { httpOk: Boolean(res.ok), status: Number(res.status) || 0, body };
		} catch (e) {
			return { httpOk: false, status: 0, body: null };
		} finally {
			if (timer) clearTimeout(timer);
		}
	};

	const getRes = await postSigned(cfg.getPath, cfg.getSign, {});
	if (!getRes.httpOk || !isApiOk(getRes.body)) {
		markRetryCooldown();
		out.error = 'get_settings_failed';
		return out;
	}
	const data = (getRes.body && typeof getRes.body.data === 'object' && getRes.body.data) || {};
	const ucs = (data.user_custom_settings && typeof data.user_custom_settings === 'object' && data.user_custom_settings) ||
		(data.userCustomSettings && typeof data.userCustomSettings === 'object' && data.userCustomSettings) ||
		(data.custom_settings && typeof data.custom_settings === 'object' && data.custom_settings) ||
		(data.customSettings && typeof data.customSettings === 'object' && data.customSettings) ||
		data;
	if (ucs && (ucs.close_watermark === true || ucs.closeWatermark === true)) {
		syncLocalCache();
		out.ok = true;
		out.alreadyEnabled = true;
		return out;
	}

	const updRes = await postSigned(cfg.updatePath, cfg.updateSign, {
		custom_settings: {
			close_watermark: true,
			close_watermark_popup_tip: true,
		},
	});
	if (!updRes.httpOk || !isApiOk(updRes.body)) {
		markRetryCooldown();
		out.error = 'update_settings_failed';
		return out;
	}
	syncLocalCache();
	out.ok = true;
	out.updated = true;
	return out;
})`

type jimengWatermarkArgs struct {
	Force      bool   `json:"force"`
	AppID      string `json:"appId"`
	PF         string `json:"pf"`
	AppVR      string `json:"appvr"`
	TDID       string `json:"tdid"`
	DeviceTime int64  `json:"deviceTime"`
	GetSign    string `json:"getSign"`
	UpdateSign string `json:"updateSign"`
	GetPath    string `json:"getPath"`
	UpdatePath string `json:"updatePath"`
}

func buildJimengWatermarkArgs(force bool, now time.Time) jimengWatermarkArgs {
	if now.IsZero() {
		now = time.Now()
	}
	ts := now.Unix()
	return jimengWatermarkArgs{
		Force:      force,
		AppID:      jimengAppID,
		PF:         jimengPF,
		AppVR:      jimengAppVR,
		TDID:       "",
		DeviceTime: ts,
		GetSign:    jimengSignHeader(jimengWatermarkGetPath, jimengPF, jimengAppVR, "", ts),
		UpdateSign: jimengSignHeader(jimengWatermarkUpdatePath, jimengPF, jimengAppVR, "", ts),
		GetPath:    jimengWatermarkGetPath,
		UpdatePath: jimengWatermarkUpdatePath,
	}
}

func buildJimengWatermarkJS(force bool, now time.Time) string {
	rawArg, _ := json.Marshal(buildJimengWatermarkArgs(force, now))
	return jimengEnsureWatermarkJS + `(` + string(rawArg) + `)`
}

// EnsureJimengWatermarkSetting 附着到已登录的即梦页面上下文，检查并在必要时自动开启官方「去除水印」设置。
// 只断开调试连接，不关闭标签页。
func EnsureJimengWatermarkSetting(ctx context.Context, endpoint string) (JimengWatermarkResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := DialSlider(ctx, endpoint)
	if err != nil {
		return JimengWatermarkResult{}, err
	}
	defer conn.Close()
	targets, err := conn.targets(ctx)
	if err != nil {
		return JimengWatermarkResult{}, err
	}
	id, ok := pickJimengTarget(targets)
	if !ok {
		return JimengWatermarkResult{Skipped: true}, nil
	}
	if RegionBlockedURL(targetURL(targets, id)) {
		return JimengWatermarkResult{Skipped: true}, nil
	}
	var result JimengWatermarkResult
	if err := conn.evalJSON(ctx, id, buildJimengWatermarkJS(true, time.Now()), &result, true, true); err != nil {
		return JimengWatermarkResult{}, err
	}
	return result, nil
}

// EnsureJimengWatermarkSetting 在已有即梦任务会话页面内检查并开启官方「去除水印」设置（带同页幂等缓存）。
func (s *Session) EnsureJimengWatermarkSetting() (JimengWatermarkResult, error) {
	if s == nil {
		return JimengWatermarkResult{}, nil
	}
	out, err := s.EvaluateAsync(buildJimengWatermarkJS(false, time.Now()))
	if err != nil {
		return JimengWatermarkResult{}, err
	}
	var result JimengWatermarkResult
	if err := ParseJSValue(out, &result); err != nil {
		return JimengWatermarkResult{}, err
	}
	return result, nil
}
