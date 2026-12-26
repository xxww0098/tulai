import { open, rm } from 'node:fs/promises';
import { pipeline } from 'node:stream/promises';

const MAX_BYTES = 1024 * 1024 * 1024;

// Renew the deadline on bytes received, even for connections that ignore abort.
export async function watchDownload(start, timeoutMs = 30_000) {
  const controller = new AbortController();
  let timer;
  let finished = false;
  let fail;
  const stalled = new Promise((_, reject) => { fail = reject; });
  function progress() {
    if (finished || controller.signal.aborted) return;
    clearTimeout(timer);
    timer = setTimeout(() => {
      const error = new Error('Chromium 内核下载长时间没有进度');
      controller.abort(error);
      fail(error);
    }, timeoutMs);
  }
  progress();
  try {
    return await Promise.race([start(progress, controller.signal), stalled]);
  } finally {
    finished = true;
    clearTimeout(timer);
  }
}

function responseSize(response, start, end, expected) {
  if (!response.body) throw new Error('空响应');
  if (response.status === 200 && start === 0) {
    const size = Number(response.headers.get('content-length') || 0);
    if (!Number.isSafeInteger(size) || size < 0 || size > MAX_BYTES) throw new Error('内核大小异常');
    return size;
  }
  if (response.status !== 206) throw new Error('HTTP ' + response.status);
  const match = /^bytes (\d+)-(\d+)\/(\d+)$/i.exec(response.headers.get('content-range') ?? '');
  const size = Number(match?.[3]);
  if (!match || !Number.isSafeInteger(size) || size > MAX_BYTES || size <= start ||
      (expected && size !== expected) || Number(match[1]) !== start || Number(match[2]) !== Math.min(end, size - 1)) {
    throw new Error('内核分段范围不匹配');
  }
  return size;
}

function readPart(url, start, end, expected, signal, opts) {
  return watchDownload(async (progress, timeout) => {
    const request = AbortSignal.any([signal, timeout]);
    const response = await opts.fetchImpl(url, {
      headers: { Range: 'bytes=' + start + '-' + end, 'Accept-Encoding': 'identity' },
      signal: request,
    });
    const reader = response.body?.getReader();
    let keepReader = false;
    try {
      const total = responseSize(response, start, end, expected);
      const range = response.status === 206;
      const target = Math.min(end + 1, total || MAX_BYTES) - start;
      const chunks = [];
      let received = 0;
      while (received < target) {
        const { done, value } = await reader.read();
        request.throwIfAborted();
        if (done) break;
        if (!value.byteLength) continue;
        progress();
        received += value.byteLength;
        if (received > MAX_BYTES || (range && received > target) || (total && received > total)) {
          throw new Error('内核下载大小超限');
        }
        chunks.push(value);
      }
      if (!received || (range && received !== target) || (total && received < target)) {
        throw new Error('内核下载不完整');
      }
      keepReader = !range && (!total || received < total);
      return { url, total, data: Buffer.concat(chunks, received), reader: keepReader ? reader : null };
    } finally {
      if (!keepReader) await reader?.cancel().catch(() => {});
    }
  }, opts.chunkStallMs);
}

// Race the same initial range on each route. Keep a winning 200 stream open
// when a server ignores Range, or resume its exact offset on a 206 mirror.
async function* transfer(urls, opts) {
  const probes = urls.map(() => new AbortController());
  let first;
  try {
    first = await Promise.any(urls.map((url, i) =>
      readPart(url, 0, opts.probeBytes - 1, 0, probes[i].signal, opts)));
  } catch (error) {
    throw new Error('Chromium 内核下载失败: ' + error.errors.map(e => e.message).join(', '));
  } finally {
    probes.forEach((probe, i) => { if (urls[i] !== first?.url) probe.abort(); });
  }

  const { total, reader } = first;
  let done = first.data.length;
  const report = () => opts.onProgress?.(done, total);
  let routes = [first.url, ...urls.filter(url => url !== first.url)];
  if (reader) {
    try {
      yield first.data;
      report();
      while (!total || done < total) {
        const next = await watchDownload(() => reader.read(), opts.chunkStallMs);
        if (next.done) {
          if (total && done < total) throw new Error('内核下载不完整');
          if (!total) opts.onProgress?.(done, done);
          return;
        }
        done += next.value.byteLength;
        if (done > (total || MAX_BYTES)) throw new Error('内核下载大小超限');
        yield next.value;
        report();
      }
      return;
    } catch (error) {
      if (!total || done >= total || routes.length === 1) throw error;
      routes = routes.slice(1);
    } finally {
      await reader.cancel().catch(() => {});
    }
  } else {
    yield first.data;
    report();
  }

  // A fixed-size batch bounds buffering and preserves order on a slow disk.
  const batch = new AbortController();
  async function chunk(start) {
    const end = Math.min(total, start + opts.chunkSize) - 1;
    let last;
    for (let attempt = 0; attempt < Math.max(2, routes.length); attempt++) {
      batch.signal.throwIfAborted();
      try {
        return (await readPart(routes[attempt % routes.length], start, end, total, batch.signal, opts)).data;
      } catch (error) {
        last = error;
      }
    }
    throw last;
  }
  try {
    while (done < total) {
      const parts = [];
      for (let start = done; start < total && parts.length < opts.concurrency; start += opts.chunkSize) {
        parts.push(chunk(start));
      }
      for (const data of await Promise.all(parts)) {
        yield data;
        done += data.length;
        report();
      }
    }
  } finally {
    batch.abort();
  }
}

export async function downloadKernel(file, urls, options = {}) {
  const opts = {
    probeBytes: 512 * 1024, chunkSize: 4 * 1024 * 1024,
    concurrency: 6, chunkStallMs: 12_000, fetchImpl: fetch, ...options,
  };
  for (const value of [opts.probeBytes, opts.chunkSize, opts.concurrency, opts.chunkStallMs]) {
    if (!Number.isSafeInteger(value) || value < 1) throw new Error('无效的内核下载参数');
  }
  await pipeline(transfer([...new Set(urls)], opts), file);
}

export async function downloadArchive(url, dest, options = {}) {
  if (!url || !dest) throw new Error('缺少 Chromium 内核下载地址或保存路径');
  const mirrors = [];
  if (url.startsWith('https://github.com/')) {
    for (const value of options.mirrors ?? []) {
      const base = String(value ?? '').trim().replace(/\/+$/, '');
      if (/^https?:\/\//i.test(base)) mirrors.push(base + '/' + url);
    }
  }
  const urls = options.directFirst ? [url, ...mirrors] : [...mirrors, url];
  const handle = await open(dest, 'wx', 0o600);
  try {
    await downloadKernel(handle.createWriteStream(), urls, options);
  } catch (error) {
    await handle.close().catch(() => {});
    await rm(dest, { force: true });
    throw error;
  }
}
