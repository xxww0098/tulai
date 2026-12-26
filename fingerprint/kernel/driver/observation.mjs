// Only executed in a throwaway, offline origin. Never evaluate a diagnostic
// script on a provider page or prompt for any permissions.
async function measure() {
  const optional = async (fn, fallback = '') => {
    try { return await fn() ?? fallback; } catch { return fallback; }
  };
  const bounded = async (fn, ms) => {
    let timer;
    try {
      return await Promise.race([optional(fn), new Promise(resolve => { timer = setTimeout(() => resolve(''), ms); })]);
    } finally { clearTimeout(timer); }
  };
  const digest = async value => {
    const bytes = typeof value === 'string' ? new TextEncoder().encode(value) : value;
    const hash = await crypto.subtle.digest('SHA-256', bytes);
    return Array.from(new Uint8Array(hash, 0, 8), v => v.toString(16).padStart(2, '0')).join('');
  };
  const drawing = async () => {
    const canvas = document.createElement('canvas');
    canvas.width = 240;
    canvas.height = 64;
    const g = canvas.getContext('2d');
    g.font = '17px sans-serif';
    g.fillStyle = 'rgb(70, 89, 120)';
    g.fillRect(1, 1, 72, 40);
    g.fillStyle = 'rgb(150, 88, 32)';
    g.fillText('Tulai 图来 · Chromium', 12.5, 23);
    try {
      const url = canvas.toDataURL();
      return url.startsWith('data:image/png') && g.getImageData(2, 2, 1, 1).data[3] ? digest(url) : 'blocked';
    } catch { return 'blocked'; }
  };
  const audio = async () => {
    const ctx = new OfflineAudioContext(1, 8192, 44100);
    const osc = ctx.createOscillator();
    osc.frequency.value = 440;
    osc.connect(ctx.destination);
    osc.start();
    const rendered = await ctx.startRendering();
    return digest(rendered.getChannelData(0));
  };
  const rects = async () => {
    const box = document.createElement('span');
    box.textContent = 'Chromium 0123';
    // Sample inline text and a text range. Chromium deliberately preserves
    // the exact boundaries of block boxes to avoid creating layout seams.
    box.style.cssText = 'font:17.5px sans-serif;white-space:nowrap';
    document.body.append(box);
    const range = document.createRange();
    range.selectNodeContents(box);
    const sample = [box, range].flatMap(target => {
      const r = target.getClientRects()[0];
      return [r.x, r.y, r.width, r.height];
    });
    return digest(sample.join(','));
  };
  const gl = document.createElement('canvas').getContext('webgl2') || document.createElement('canvas').getContext('webgl');
  const debug = gl?.getExtension('WEBGL_debug_renderer_info');
  const gpu = async () => {
    const adapter = await navigator.gpu?.requestAdapter();
    return adapter?.info ? [adapter.info.vendor, adapter.info.architecture].filter(Boolean).join(' · ') : '';
  };
  const permission = name => optional(async () => (await navigator.permissions.query({name})).state);
  const voices = async () => {
    if (!window.speechSynthesis) return '';
    if (!speechSynthesis.getVoices().length) {
      await bounded(() => new Promise(done => speechSynthesis.addEventListener('voiceschanged', done, {once:true})), 320);
    }
    return String(speechSynthesis.getVoices().length);
  };
  // Verify a dedicated worker sees the same device without requesting any
  // network resource. The worker exits before its temporary origin is closed.
  const workerValues = async () => {
    const code = 'postMessage({cores:navigator.hardwareConcurrency,memory:navigator.deviceMemory,language:navigator.language})';
    const url = URL.createObjectURL(new Blob([code], {type: 'text/javascript'}));
    let worker;
    try {
      worker = new Worker(url);
      return await bounded(() => new Promise(resolve => {
        worker.onmessage = event => resolve(event.data);
        worker.onerror = () => resolve(null);
      }), 1500);
    } finally {
      worker?.terminate();
      URL.revokeObjectURL(url);
    }
  };
  const ua = navigator.userAgentData;
  const [client, canvas, audioHash, layout, adapter, camera, microphone, geolocation, fonts, voiceCount, worker] = await Promise.all([
    optional(() => ua.getHighEntropyValues(['architecture', 'platformVersion', 'bitness']), {}),
    optional(drawing), bounded(audio, 1500), optional(rects), bounded(gpu, 2000),
    permission('camera'), permission('microphone'), permission('geolocation'), permission('local-fonts'), optional(voices), optional(workerValues),
  ]);
  return {
    worker: worker || null,
    major: navigator.userAgent.match(/\b(?:Chrome|Chromium)\/(\d+)/)?.[1],
    ua: navigator.userAgent, platform: navigator.platform, os: ua?.platform, osVersion: client.platformVersion,
    architecture: client.architecture, mobile: ua?.mobile, touch: navigator.maxTouchPoints > 0,
    cores: navigator.hardwareConcurrency, memory: navigator.deviceMemory, language: navigator.language,
    timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    width: screen.width, height: screen.height, dpr: devicePixelRatio,
    availWidth: screen.availWidth, availHeight: screen.availHeight,
    viewportWidth: innerWidth, viewportHeight: innerHeight,
    appearance: matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light',
    glVendor: debug ? gl.getParameter(debug.UNMASKED_VENDOR_WEBGL) : '',
    gl: debug ? gl.getParameter(debug.UNMASKED_RENDERER_WEBGL) : gl ? 'blocked' : '',
    adapter, canvas, audio: audioHash, rects: layout, camera, microphone, geolocation, fonts, voiceCount,
  };
}

export async function observe(browser, options, signal) {
  signal.throwIfAborted();
  const {proxy, ...settings} = options;
  const isolated = await browser.newContext({...settings, offline: true, serviceWorkers: 'block'});
  let closing;
  const close = () => closing ??= isolated.close().catch(() => {});
  const abort = () => { void close(); };
  signal.addEventListener('abort', abort, {once: true});
  try {
    signal.throwIfAborted();
    const local = 'https://tulai.invalid/observation';
    let request;
    await isolated.route('**/*', route => {
      const navigation = route.request();
      if (navigation.url() !== local) return route.abort();
      // Read an allowlist from the intercepted navigation. Nothing goes on
      // the wire, and no cookie or other arbitrary header enters the report.
      const headers = navigation.headers();
      request = {
        language: headers['accept-language']?.split(/[,;]/, 1)[0].trim(),
        platform: headers['sec-ch-ua-platform']?.replace(/^"|"$/g, ''),
        mobile: headers['sec-ch-ua-mobile'],
      };
      return route.fulfill({status: 200, contentType: 'text/html; charset=utf-8',
        body: '<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1"><title>图来 · 本地设备检测</title><body></body>'});
    });
    const page = await isolated.newPage();
    await page.goto(local, {waitUntil: 'domcontentloaded', timeout: 5000});
    return {...await page.evaluate(measure), request};
  } finally {
    signal.removeEventListener('abort', abort);
    await close();
  }
}
