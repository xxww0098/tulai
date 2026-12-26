import {createHash, randomBytes} from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export const HOST_DISPLAY_FILE = '.tulai-host-display.json';
const DEFAULT_COLOR_DEPTH = 24;
const VALID_DPR = new Set([1, 1.25, 1.5, 2]);

// Keep Playwright's mock keychain for isolated, temporary macOS profiles.
// Persistent accounts must use the system keychain. Resolve both paths as
// macOS commonly exposes the same temp directory via /var and /private/var.
export function ignoredDefaultArgs(profile, platform = process.platform, temp = os.tmpdir()) {
  const ignored = ['--enable-automation', '--hide-scrollbars', '--force-color-profile=srgb'];
  if (platform === 'darwin') {
    const relative = path.relative(fs.realpathSync(temp), fs.realpathSync(profile));
    if (!relative || path.isAbsolute(relative) || relative === '..' || relative.startsWith('..' + path.sep)) {
      ignored.push('--use-mock-keychain');
    }
  }
  return ignored;
}

function validateScreen(screen, mobile) {
  if (mobile) {
    if (!screen || !Number.isInteger(screen.width) || !Number.isInteger(screen.height) ||
        screen.width < 320 || screen.width > 640 || screen.height < screen.width || screen.height > 1200 ||
        screen.windowWidth !== screen.width || screen.windowHeight !== screen.height ||
        screen.availTop !== 0 || screen.availBottom !== 0 || screen.windowX !== 0 || screen.windowY !== 0 ||
        ![2, 2.5, 2.625, 2.8125, 3].includes(screen.dpr)) {
      throw new Error('触控屏幕配置无效');
    }
    return {...screen};
  }
  if (!screen || typeof screen !== 'object' || Array.isArray(screen) ||
      !Number.isInteger(screen.width) || screen.width < 1024 || screen.width > 7680 ||
      !Number.isInteger(screen.height) || screen.height < 720 || screen.height > 4320 ||
      !Number.isInteger(screen.availTop) || screen.availTop < 0 ||
      !Number.isInteger(screen.availBottom) || screen.availBottom < 0 ||
      screen.availTop + screen.availBottom >= screen.height ||
      !VALID_DPR.has(screen.dpr) ||
      !Number.isInteger(screen.windowWidth) || screen.windowWidth < 1024 || screen.windowWidth > screen.width ||
      !Number.isInteger(screen.windowHeight) || screen.windowHeight < 600 || screen.windowHeight > screen.height - screen.availTop - screen.availBottom) {
    throw new Error('账号指纹文件不完整，请恢复原文件后重试');
  }
  const maxX = screen.width - screen.windowWidth;
  const maxY = screen.height - screen.availBottom - screen.windowHeight;
  if (!Number.isInteger(screen.windowX) || screen.windowX < 0 || screen.windowX > maxX ||
      !Number.isInteger(screen.windowY) || screen.windowY < screen.availTop || screen.windowY > maxY) {
    throw new Error('账号指纹窗口位置无效');
  }
  return { ...screen };
}

// Go owns the profile file. Check the launch snapshot once at the pipe boundary.
export function validateFingerprintIdentity(input, mobile = false) {
  if (!input) throw new Error('账号缺少指纹内核生成的配置文件');
  const {seed, hardwareConcurrency, deviceMemory, screen} = input;
  if (!Number.isInteger(seed) || seed < 1 || seed > 0x7fffffff ||
      !Number.isInteger(hardwareConcurrency) || hardwareConcurrency < 2 || hardwareConcurrency > 64 ||
      ![2, 4, 8].includes(deviceMemory)) {
    throw new Error('账号指纹配置无效');
  }
  return {seed, hardwareConcurrency, deviceMemory, screen: validateScreen(screen, mobile)};
}

// Evaluated in a headed page: the display a real window on this host reports.
export const HOST_DISPLAY_EXPRESSION = `({width:screen.width,height:screen.height,availLeft:screen.availLeft,
availTop:screen.availTop,availRight:screen.width-screen.availLeft-screen.availWidth,
availBottom:screen.height-screen.availTop-screen.availHeight,dpr:devicePixelRatio,
colorDepth:screen.colorDepth,p3:matchMedia('(color-gamut: p3)').matches,
hdr:matchMedia('(dynamic-range: high)').matches,extended:screen.isExtended===true})`;

// validateHostDisplay accepts the real display a headed page reported and
// returns a normalized copy, or null when the record is unusable. It is only a
// cache: an unusable record falls back to the account's own screen preset.
export function validateHostDisplay(saved) {
  if (!saved || typeof saved !== 'object' || Array.isArray(saved)) return null;
  const { width, height, availLeft, availTop, availRight, availBottom, dpr, colorDepth } = saved;
  if (![width, height, availLeft, availTop, availRight, availBottom].every(Number.isInteger) ||
      width < 320 || width > 16384 || height < 240 || height > 16384 ||
      availLeft < 0 || availTop < 0 || availRight < 0 || availBottom < 0 ||
      availLeft + availRight >= width || availTop + availBottom >= height ||
      typeof dpr !== 'number' || !(dpr >= 0.5 && dpr <= 8) ||
      !Number.isInteger(colorDepth) || colorDepth < 1 || colorDepth > 64) {
    return null;
  }
  return {
    width, height, availLeft, availTop, availRight, availBottom, dpr, colorDepth,
    p3: saved.p3 === true,
    hdr: saved.hdr === true,
    extended: saved.extended === true,
  };
}

export function readHostDisplay(profile) {
  try {
    const file = path.join(path.resolve(profile), HOST_DISPLAY_FILE);
    const info = fs.lstatSync(file);
    if (!info.isFile() || info.size > 4096) return null;
    const raw = JSON.parse(fs.readFileSync(file, 'utf8'));
    return validateHostDisplay(raw);
  } catch {
    return null;
  }
}

// The display seen by one account must not change a sibling's next launch.
// Store it atomically inside the same private profile as the device settings.
export function writeHostDisplay(profile, display) {
  const valid = validateHostDisplay(display);
  if (!valid) return false;
  const parent = path.resolve(profile);
  const temporary = path.join(parent, `.tulai-host-display-${process.pid}-${randomBytes(8).toString('hex')}.tmp`);
  let fd;
  try {
    fd = fs.openSync(temporary, 'wx', 0o600);
  } catch {
    return false;
  }
  try {
    try {
      fs.writeFileSync(fd, JSON.stringify(valid));
    } finally {
      fs.closeSync(fd);
    }
    fs.renameSync(temporary, path.join(parent, HOST_DISPLAY_FILE));
  } catch {
    try { fs.rmSync(temporary, {force: true}); } catch { /* best effort */ }
    return false;
  }
  return true;
}

// A headed session records the host work area. Use it for subsequent headless
// sessions of this account, or use the preset until the first headed launch.
function launchScreen(valid, display) {
  const { width, height, availTop, availBottom, dpr } = valid.screen;
  return display
    ? { ...display }
    : { width, height, availLeft: 0, availTop, availRight: 0, availBottom, dpr, colorDepth: DEFAULT_COLOR_DEPTH, p3: false, extended: false };
}

// Media features a headless launch emulates on every page. A wide-gamut host
// reports P3 in a headed window, but the only switch that makes a headless page
// say so, display-p3-d65, recolors every capture. Emulating the feature answers
// the query the way the real display does and leaves rendering alone. An HDR
// host needs nothing here: its hdr10 profile already reports P3.
export function emulatedMedia(display, headless) {
  if (!headless || !display) return [];
  const valid = validateHostDisplay(display);
  return valid && valid.p3 && !valid.hdr ? [{ name: 'color-gamut', value: 'p3' }] : [];
}

// Leave automatic desktop windows resizable. A chosen display also fixes
// deviceScaleFactor in headed sessions, where --screen-info has no effect.
export function deviceContext(params) {
  if (!params.fixedScreen) return {viewport: null};
  const {screen} = validateFingerprintIdentity(params.identity, params.mobile);
  const width = params.windowWidth || screen.windowWidth;
  const height = params.windowHeight || screen.windowHeight;
  return {
    viewport: {width, height},
    screen: {width: screen.width, height: screen.height},
    deviceScaleFactor: screen.dpr,
    ...(params.mobile ? {isMobile: true, hasTouch: true} : {}),
  };
}

function policyArgs(seed, options) {
  const args = [];
  const supports = feature => options.capabilities?.includes(feature);
  const noise = (key, mode) => {
    if (mode === 'native' || (!mode && !supports(key))) return;
    // Stable but distinct streams. Changing one policy never resets the others.
    const bytes = createHash('sha256').update(`tulai/${key}/${seed}`).digest();
    args.push(`--moltskin-${key}=${bytes.readUInt32BE(0) || 1}`);
  };
  noise('audio-noise', options.audio);
  noise('client-rects-noise', options.clientRects);
  if (options.platform) args.push(`--moltskin-platform=${options.platform}`);
  if (options.mobile) args.push('--touch-events=enabled', '--enable-viewport');
  const g = options.graphics;
  if (g?.name && supports('webgl-info') && supports('webgpu')) {
    args.push(`--moltskin-webgl-vendor=${g.vendor}`, `--moltskin-webgl-renderer=${g.renderer}`,
      `--moltskin-webgpu-vendor=${g.gpuVendor}`, `--moltskin-webgpu-architecture=${g.architecture}`);
    if (supports('webgl-gpu-families')) args.push(`--moltskin-webgl-profile=${g.family}`);
  }
  if (options.webgl === 'block') args.push('--moltskin-block-webgl-debug-info');
  if (options.fonts === 'restrict') {
    args.push('--moltskin-disable-local-font-access', `--moltskin-font-filter=${options.family}`);
  }
  if (options.speech === 'factory') args.push('--moltskin-speech-factory-only');
  if (options.speech === 'locale') args.push(`--moltskin-speech-voices=${options.lang}`);
  if (options.mediaCapture === 'block') args.push('--moltskin-block-media-capture');
  if (options.geolocation === 'block') args.push('--moltskin-block-geolocation');
  if (options.geolocation === 'custom') {
    const {latitude = 0, longitude = 0, accuracy} = options;
    args.push(`--moltskin-geolocation=${latitude.toFixed(6)},${longitude.toFixed(6)},${accuracy}`);
  }
  return args;
}

export function buildFingerprintArgs(identity, options = {}) {
  const valid = validateFingerprintIdentity(identity, options.mobile);
  const display = options.fixedScreen ? null : validateHostDisplay(options.display);
  const screen = launchScreen(valid, display);
  const args = [
    '--moltskin-brand=chrome',
    '--moltskin-hide-webdriver',
    ...(options.canvas === 'block' ? ['--moltskin-block-canvas-readback'] :
      options.canvas === 'native' ? [] : [`--moltskin-canvas-noise=${valid.seed}`]),
    ...policyArgs(valid.seed, options),
    `--moltskin-hardware-seed=${valid.seed}`,
    `--moltskin-hardware-concurrency=${valid.hardwareConcurrency}`,
    `--moltskin-device-memory=${valid.deviceMemory}`,
  ];
  // Keep the window inside the work area of the display pages see. Headed and
  // headless sessions of one account then report the same screen.
  const workWidth = screen.width - screen.availLeft - screen.availRight;
  const workHeight = screen.height - screen.availTop - screen.availBottom;
  const windowWidth = Math.min(options.windowWidth || valid.screen.windowWidth, workWidth);
  const windowHeight = Math.min(options.windowHeight || valid.screen.windowHeight, workHeight);
  args.push(
    `--window-size=${windowWidth},${windowHeight}`,
  );
  if (options.headless || display) {
    const x = Math.min(Math.max(valid.screen.windowX, 0), workWidth - windowWidth) + screen.availLeft;
    const y = Math.min(Math.max(valid.screen.windowY, screen.availTop), screen.availTop + workHeight - windowHeight);
    args.push(`--window-position=${x},${y}`);
  }
  if (options.fixedScreen || (options.headless && !display)) {
    // The native switch requires both depth and scale. A cached real monitor
    // uses --screen-info alone to preserve its exact work-area origin.
    args.push(`--moltskin-screen-metrics=${screen.width}x${screen.height}x${screen.colorDepth}@${screen.dpr}|${workWidth}x${workHeight}`);
  }
  if (options.headless) {
    // Headless Chromium defaults to an 800x600 virtual screen; describe the
    // display instead. Sizes and insets are physical pixels.
    const scale = value => Math.round(value * screen.dpr);
    const parts = [`${scale(screen.width)}x${scale(screen.height)}`];
    for (const [key, value] of [['workAreaLeft', screen.availLeft], ['workAreaTop', screen.availTop], ['workAreaRight', screen.availRight], ['workAreaBottom', screen.availBottom]]) {
      if (value > 0) parts.push(`${key}=${scale(value)}`);
    }
    if (screen.dpr !== 1) parts.push(`devicePixelRatio=${screen.dpr}`);
    if (screen.colorDepth !== DEFAULT_COLOR_DEPTH) parts.push(`colorDepth=${screen.colorDepth}`);
    // isExtended is readable without the Window Management permission, so keep it.
    args.push(`--screen-info={${parts.join(' ')}}${screen.extended ? '{1920x1080 isInternal=false}' : ''}`);
    // The virtual display is plain sRGB. An HDR host reports P3 and HDR in a
    // headed window; hdr10 reproduces both without shifting capture colors.
    if (screen.hdr) args.push('--force-color-profile=hdr10');
  }
  if (typeof options.lang === 'string' && options.lang.trim()) {
    const lang = options.lang.trim();
    const base = lang.split('-')[0];
    args.push(`--lang=${lang}`, `--moltskin-locale=${lang}`, `--accept-lang=${base === lang ? lang : lang + ',' + base}`);
  }
  const hasProxy = typeof options.proxy === 'string'
    ? options.proxy.trim().length > 0
    : Boolean(options.proxy);
  if (options.directNetwork) {
    args.push('--no-proxy-server');
  }
  // A per-account setting may tighten the proxy policy but never relax it.
  const rtc = hasProxy || options.webRtc === 'proxy' ? 'disable_non_proxied_udp'
    : options.webRtc === 'public' ? 'default_public_interface_only' : '';
  if (rtc) args.push(`--force-webrtc-ip-handling-policy=${rtc}`, `--webrtc-ip-handling-policy=${rtc}`);
  return args;
}
